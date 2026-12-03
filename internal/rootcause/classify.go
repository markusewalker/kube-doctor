package rootcause

import (
	"fmt"
	"slices"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type cause struct {
	confidence       models.Confidence
	confidenceReason string
	evidence         []string
	kind             models.CauseKind
	reason           string
	resource         models.ObjectRef
	summary          string
}

var (
	imagePullReasons = map[string]bool{"ImagePullBackOff": true, "ErrImagePull": true, "InvalidImageName": true}
	startupReasons   = map[string]bool{"ContainerCreating": true, "PodInitializing": true, "CreateContainerError": true, "CreateContainerConfigError": true}
)

func classifyPod(g *graph.Graph, pod models.Pod) (cause, bool) {
	ref := graph.PodRef(pod.Namespace, pod.Name)
	podName := pod.Namespace + "/" + pod.Name

	// Scenario: The node the pod runs on is not ready.
	if node, ok := g.NodeOf(pod); ok && !node.Ready {
		ev := []string{fmt.Sprintf("node %q is not Ready", node.Name), fmt.Sprintf("pod %s is scheduled on node %q", podName, node.Name)}

		var readyDetail string

		for _, c := range node.Conditions {
			if c.Type == "Ready" && c.Status != "True" {
				line := fmt.Sprintf("Ready=%s (%s): %s", c.Status, c.Reason, c.Message)
				ev = append(ev, "node condition "+line)

				if readyDetail == "" {
					readyDetail = line
				}
			}
		}

		confidence, reason := models.ConfidenceHigh, "the node reports a Ready condition that is not True"
		if len(node.Conditions) == 0 {
			confidence, reason = models.ConfidenceMedium, "the node reports no Ready condition at all"
		}

		return cause{
			confidence:       confidence,
			confidenceReason: reason,
			kind:             models.CauseNodeNotReady,
			reason:           readyDetail,
			resource:         graph.NodeRef(node.Name),
			summary:          fmt.Sprintf("Node %s is not Ready, so pods on it are unhealthy", node.Name),
			evidence:         ev,
		}, true
	}

	// Scenario: A container cannot pull its image.
	for _, c := range pod.Containers {
		if c.State == models.ContainerStateWaiting && imagePullReasons[c.Reason] {
			ev := []string{fmt.Sprintf("pod %s container %q is waiting: %s %s", podName, c.Name, c.Reason, c.Message)}

			// Only pull-related events count: BackOff is also reported for crashing containers.
			pulls := eventsWhere(g, ref, func(e models.Event) bool {
				return (e.Reason == "Failed" || e.Reason == "BackOff") && strings.Contains(strings.ToLower(e.Message), "pull")
			})
			pullEvents := formatEvents(pulls)
			ev = append(ev, pullEvents...)

			confidence, reason := models.ConfidenceMedium, "the container is waiting on an image pull, but no pull events corroborate it"
			if len(pullEvents) > 0 {
				confidence, reason = models.ConfidenceHigh, fmt.Sprintf("the container state and %d pull-failure event(s) agree", len(pullEvents))
			}

			return cause{
				confidence:       confidence,
				confidenceReason: reason,
				kind:             models.CauseImagePullFailure,
				reason:           imagePullReason(c, pulls),
				resource:         ref,
				summary:          fmt.Sprintf("Pod %s cannot pull its container image", podName),
				evidence:         ev,
			}, true
		}
	}

	// Scenario: Containers are crashing, either from running out of memory or from an application error.
	if pod.IsCrashLooping() {
		var evidenceLines []string

		oom := false

		var oomReason, exitReason string

		for _, c := range pod.Containers {
			if !c.IsCrashLooping() {
				continue
			}

			if exitReason == "" && c.LastTerminatedExitCode != 0 {
				exitReason = fmt.Sprintf("container %q exited with code %d", c.Name, c.LastTerminatedExitCode)
			}

			if oomReason == "" && c.LastTerminatedReason == "OOMKilled" {
				oomReason = fmt.Sprintf("container %q was killed for exceeding its memory limit (exit code %d)", c.Name, c.LastTerminatedExitCode)
			}

			line := fmt.Sprintf("pod %s container %q is in CrashLoopBackOff with %d restarts", podName, c.Name, c.RestartCount)
			if c.LastTerminatedReason != "" {
				line += fmt.Sprintf("; last termination: %s (exit code %d)", c.LastTerminatedReason, c.LastTerminatedExitCode)
			}

			evidenceLines = append(evidenceLines, line)
			oom = oom || c.LastTerminatedReason == "OOMKilled"
		}

		if oom {
			return cause{
				confidence:       models.ConfidenceHigh,
				confidenceReason: "the container's last termination reason is OOMKilled",
				kind:             models.CauseOOMKilled,
				reason:           oomReason,
				resource:         ref,
				summary:          fmt.Sprintf("Pod %s is being killed for exceeding its memory limit", podName),
				evidence:         evidenceLines,
			}, true
		}

		// The crash itself is certain, but why the application fails is only visible in its logs.
		confidence, reason := models.ConfidenceLow, "the container is crash looping but no termination details were reported"
		if hasNonZeroExit(pod) {
			confidence, reason = models.ConfidenceMedium, "the container is crash looping with a non-zero exit code; the application error itself is not visible without logs"
		}

		return cause{
			confidence:       confidence,
			confidenceReason: reason,
			kind:             models.CauseApplicationCrash,
			reason:           exitReason,
			resource:         ref,
			summary:          fmt.Sprintf("Application in pod %s keeps crashing", podName),
			evidence:         evidenceLines,
		}, true
	}

	// Scenario: The scheduler cannot place the pod.
	if cond, ok := condition(pod.Conditions, "PodScheduled"); ok && cond.Status == "False" && cond.Reason == "Unschedulable" {
		ev := append([]string{"PodScheduled=False (Unschedulable): " + cond.Message}, eventEvidence(g, ref, "FailedScheduling")...)
		msg := strings.ToLower(cond.Message)

		switch {
		case strings.Contains(msg, "persistentvolumeclaim") || strings.Contains(msg, "unbound"):
			return cause{
				confidence:       models.ConfidenceHigh,
				confidenceReason: "the scheduler itself reports an unbound PersistentVolumeClaim",
				kind:             models.CauseStorageUnavailable,
				reason:           cond.Message,
				resource:         ref,
				summary:          fmt.Sprintf("Pod %s is waiting on storage that is not bound", podName),
				evidence:         ev,
			}, true

		case strings.Contains(msg, "insufficient"):
			return cause{
				confidence:       models.ConfidenceHigh,
				confidenceReason: "the scheduler itself reports insufficient node resources",
				kind:             models.CauseInsufficientResources,
				reason:           cond.Message,
				resource:         ref,
				summary:          fmt.Sprintf("No node has enough free resources for pod %s", podName),
				evidence:         ev,
			}, true

		default:
			return cause{
				confidence:       models.ConfidenceMedium,
				confidenceReason: "the pod is unschedulable, but the specific constraint was not identified from the scheduler message",
				kind:             models.CauseSchedulingConstraint,
				reason:           cond.Message,
				resource:         ref,
				summary:          fmt.Sprintf("Scheduling constraints (taints, selectors or affinity) prevent pod %s from being placed", podName),
				evidence:         ev,
			}, true
		}
	}

	// Scenario: The pod is scheduled but its containers cannot start (volumes, sandbox, network).
	for _, c := range pod.Containers {
		if c.State == models.ContainerStateWaiting && startupReasons[c.Reason] {
			startEvents := eventsWhere(g, ref, func(e models.Event) bool {
				return slices.Contains([]string{"FailedMount", "FailedAttachVolume", "FailedCreatePodSandBox", "FailedCreate"}, e.Reason)
			})

			ev := formatEvents(startEvents)
			if len(ev) == 0 {
				continue
			}

			ev = append([]string{fmt.Sprintf("pod %s container %q is waiting: %s", podName, c.Name, c.Reason)}, ev...)

			return cause{
				confidence:       models.ConfidenceMedium,
				confidenceReason: "the container is stuck starting and failure events were reported, but the underlying fault is not confirmed",
				kind:             models.CauseContainerStartFailure,
				reason:           startEvents[0].Message,
				resource:         ref,
				summary:          fmt.Sprintf("Containers in pod %s cannot start", podName),
				evidence:         ev,
			}, true
		}
	}

	// Scenario: The pod is running but not ready.
	if ready, ok := condition(pod.Conditions, "Ready"); pod.Phase == "Running" && ok && ready.Status == "False" {
		ev := []string{fmt.Sprintf("pod %s is Running but not Ready", podName)}

		for _, c := range pod.Containers {
			if !c.Ready {
				ev = append(ev, fmt.Sprintf("container %q is not ready", c.Name))
			}
		}

		probes := eventsWhere(g, ref, func(e models.Event) bool { return e.Reason == "Unhealthy" })
		probeEvents := formatEvents(probes)
		ev = append(ev, probeEvents...)

		readinessReason := "the pod is Running but its containers are not Ready"
		if len(probes) > 0 {
			readinessReason = probes[0].Message
		}

		confidence, reason := models.ConfidenceLow, "the pod is not Ready but no probe failures were reported; it may still be starting"
		if len(probeEvents) > 0 {
			confidence, reason = models.ConfidenceHigh, "the kubelet reported probe failures for this pod"
		}

		return cause{
			confidence:       confidence,
			confidenceReason: reason,
			kind:             models.CauseReadinessFailure,
			reason:           readinessReason,
			resource:         ref,
			summary:          fmt.Sprintf("Pod %s is running but failing its readiness checks", podName),
			evidence:         ev,
		}, true
	}

	return cause{}, false
}

func condition(conditions []models.Condition, typ string) (models.Condition, bool) {
	for _, c := range conditions {
		if c.Type == typ {
			return c, true
		}
	}

	return models.Condition{}, false
}

func eventEvidence(g *graph.Graph, ref models.ObjectRef, reasons ...string) []string {
	return eventEvidenceWhere(g, ref, func(e models.Event) bool { return slices.Contains(reasons, e.Reason) })
}

// eventEvidenceWhere is a function that formats the warning events on ref accepted by match.
func eventEvidenceWhere(g *graph.Graph, ref models.ObjectRef, match func(models.Event) bool) []string {
	return formatEvents(eventsWhere(g, ref, match))
}

// eventsWhere is a function that returns the warning events on ref accepted by match.
func eventsWhere(g *graph.Graph, ref models.ObjectRef, match func(models.Event) bool) []models.Event {
	var out []models.Event

	for _, e := range g.EventsFor(ref) {
		if e.Type == models.EventTypeWarning && match(e) {
			out = append(out, e)
		}
	}

	return out
}

func formatEvents(events []models.Event) []string {
	out := make([]string, 0, len(events))

	for _, e := range events {
		out = append(out, fmt.Sprintf("event %s (x%d): %s", e.Reason, e.Count, e.Message))
	}

	return out
}

func hasNonZeroExit(pod models.Pod) bool {
	for _, c := range pod.Containers {
		if c.IsCrashLooping() && c.LastTerminatedExitCode != 0 {
			return true
		}
	}

	return false
}
