package rules

import (
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	RestartsRecoveredThreshold = 3
	reasonOOMKilled            = "OOMKilled"
)

type PodCrashLoop struct{}

func (*PodCrashLoop) ID() string { return "pod-crashloop" }

// Evaluate is a function that checks for pods in CrashLoopBackOff and returns findings, accordingly.
func (*PodCrashLoop) Evaluate(snapshot diagnostics.Snapshot) []models.Finding {
	var findings []models.Finding

	for _, pod := range snapshot.Pods {
		var evidence []string

		crashing := 0
		oom := false

		// Iterate through the containers of the pod to check for crash loops and OOMKilled events.
		for _, c := range pod.Containers {
			if !c.IsCrashLooping() {
				continue
			}

			crashing++
			report := fmt.Sprintf("container %q is in CrashLoopBackOff with %d restarts", c.Name, c.RestartCount)

			if c.LastTerminatedReason != "" {
				report += fmt.Sprintf("; last termination: %s (exit code %d)", c.LastTerminatedReason, c.LastTerminatedExitCode)
			}

			if c.LastTerminatedReason == reasonOOMKilled {
				oom = true
			}

			evidence = append(evidence, report)
		}

		if crashing == 0 {
			continue
		}

		ref := podRef(pod)

		for _, e := range eventsFor(snapshot.Events, ref) {
			evidence = append(evidence, fmt.Sprintf("event %s (x%d): %s", e.Reason, e.Count, e.Message))
		}

		severity := models.SeverityHigh
		if oom || crashing == len(pod.Containers) {
			severity = models.SeverityCritical
		}

		findings = append(findings, models.Finding{
			Title:       "Pod is in CrashLoopBackOff state",
			Description: fmt.Sprintf("%d of %d containers in the pod are repeatedly crashing and being restarted.", crashing, len(pod.Containers)),
			Evidence:    evidence,
			Resource:    ref,
			Severity:    severity,
		})
	}

	return findings
}
