package rules

import (
	"fmt"
	"time"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	HighSeverityTitle      = "Pod cannot be scheduled"
	MediumSeverityTitle    = "Pod has been Pending too long"
	Pending                = "Pending"
	Unschedulable          = "Unschedulable"
	UnschedulableCondition = "PodScheduled=False (Unschedulable)"
)

type PodPending struct{}

func (*PodPending) ID() string { return "pod-pending" }

func (*PodPending) Evaluate(snapshot diagnostics.Snapshot) []models.Finding {
	var findings []models.Finding

	now := snapshot.Time()

	// Iterate through the pods in the snapshot to check for pending pods.
	for _, pod := range snapshot.Pods {
		if pod.Phase != Pending {
			continue
		}

		ref := podRef(pod)

		var (
			evidence []string
			severity models.Severity
			title    string
		)

		// Check to see if the pod is unschedulable. If yes, mark it as high severity. Else, check if it
		// pod has been pending for too long and mark it as medium severity.
		if cond, ok := unschedulable(pod); ok {
			severity = models.SeverityHigh
			title = HighSeverityTitle

			evidence = append(evidence, UnschedulableCondition+": "+cond.Message)
		} else {
			if pod.CreationTime.IsZero() || now.Sub(pod.CreationTime) < timeout.FiveMinuteTimeout {
				continue
			}

			severity = models.SeverityMedium
			title = MediumSeverityTitle

			evidence = append(evidence, fmt.Sprintf("pod has been Pending for %s", now.Sub(pod.CreationTime).Round(time.Second)))

			for _, c := range pod.Containers {
				if c.State == models.ContainerStateWaiting && c.Reason != "" {
					evidence = append(evidence, fmt.Sprintf("container %q is waiting: %s %s", c.Name, c.Reason, c.Message))
				}
			}
		}

		for _, e := range eventsFor(snapshot.Events, ref) {
			evidence = append(evidence, fmt.Sprintf("event %s (x%d): %s", e.Reason, e.Count, e.Message))
		}

		findings = append(findings, models.Finding{
			Title:       title,
			Description: "The pod has not started running.",
			Evidence:    evidence,
			Resource:    ref,
			Severity:    severity,
		})
	}

	return findings
}

// unschedulable is a function that checks if a pod is unschedulable based on its conditions.
func unschedulable(pod models.Pod) (models.Condition, bool) {
	for _, c := range pod.Conditions {
		if c.Type == "PodScheduled" && c.Status == "False" && c.Reason == "Unschedulable" {
			return c, true
		}
	}

	return models.Condition{}, false
}
