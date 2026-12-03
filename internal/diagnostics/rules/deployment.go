package rules

import (
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	reasonProgressDeadlineExceeded = "ProgressDeadlineExceeded"
)

type DeploymentUnavailable struct{}

func (*DeploymentUnavailable) ID() string { return "deployment-unavailable" }

func (*DeploymentUnavailable) Evaluate(snapshot diagnostics.Snapshot) []models.Finding {
	var findings []models.Finding

	// Iterate through the deployments in the snapshot to check for unavailable replicas.
	for _, d := range snapshot.Deployments {
		if d.DesiredReplicas == 0 || d.AvailableReplicas >= d.DesiredReplicas {
			continue
		}

		severity := models.SeverityMedium

		if d.AvailableReplicas == 0 {
			severity = models.SeverityCritical
		}

		evidence := []string{fmt.Sprintf("desired=%d updated=%d ready=%d available=%d",
			d.DesiredReplicas, d.UpdatedReplicas, d.ReadyReplicas, d.AvailableReplicas)}

		// Iterate through the conditions of the deployment to check for progress and availability issues.
		for _, c := range d.Conditions {
			if c.Type == "Progressing" && c.Status == "False" && c.Reason == reasonProgressDeadlineExceeded {
				evidence = append(evidence, "rollout exceeded its progress deadline: "+c.Message)

				if severity.Rank() < models.SeverityHigh.Rank() {
					severity = models.SeverityHigh
				}
			}

			if c.Type == "Available" && c.Status == "False" && c.Message != "" {
				evidence = append(evidence, "Available=False: "+c.Message)
			}
		}

		findings = append(findings, models.Finding{
			Title:       "Deployment has unavailable replicas",
			Description: fmt.Sprintf("%d of %d desired replicas are available.", d.AvailableReplicas, d.DesiredReplicas),
			Evidence:    evidence,
			Resource:    models.ObjectRef{Kind: "Deployment", Name: d.Name, Namespace: d.Namespace},
			Severity:    severity,
		})
	}

	return findings
}
