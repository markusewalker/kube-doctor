package rules

import (
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type PodRestarts struct{}

func (*PodRestarts) ID() string { return "pod-restarts" }

// Evaluate is a function that checks for pods whose containers restarted repeatedly but are now
// running and returns findings.
func (*PodRestarts) Evaluate(snapshot diagnostics.Snapshot) []models.Finding {
	var findings []models.Finding

	for _, pod := range snapshot.Pods {
		if pod.IsCrashLooping() {
			continue
		}

		var evidence []string

		// Iterate through the containers of the pod to check for repeated restarts.
		for _, c := range pod.Containers {
			if c.State != models.ContainerStateRunning || c.RestartCount < RestartsRecoveredThreshold || c.LastTerminatedExitCode == 0 {
				continue
			}

			report := fmt.Sprintf("container %q restarted %d times and is now running", c.Name, c.RestartCount)
			if c.LastTerminatedReason != "" {
				report += fmt.Sprintf("; last termination: %s (exit code %d)", c.LastTerminatedReason, c.LastTerminatedExitCode)
			}

			evidence = append(evidence, report)
		}

		if len(evidence) == 0 {
			continue
		}

		findings = append(findings, models.Finding{
			Title:       "Pod containers restarted repeatedly",
			Description: "Containers crashed several times before recovering; the problem may recur.",
			Evidence:    evidence,
			Resource:    podRef(pod),
			Severity:    models.SeverityLow,
		})
	}

	return findings
}
