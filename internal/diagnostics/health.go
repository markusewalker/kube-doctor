package diagnostics

import (
	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	StatusHealthy  = "Healthy"
	StatusDegraded = "Degraded"
)

// AssessHealth is a function that builds a HealthReport from collected nodes, pods and deployments.
func AssessHealth(clusterName string, nodes []models.Node, pods []models.Pod, deployments []models.Deployment) models.HealthReport {
	report := models.HealthReport{
		ClusterName:      clusterName,
		TotalDeployments: len(deployments),
		TotalNodes:       len(nodes),
		TotalPods:        len(pods),
	}

	for _, node := range nodes {
		if node.Ready {
			report.ReadyNodes++
		}
	}

	for _, pod := range pods {
		switch pod.Phase {
		case "Running":
			report.RunningPods++
		case "Pending":
			report.PendingPods++
		case "Failed":
			report.FailedPods++
		}

		if pod.Restarts() > 0 {
			report.RestartingPods++
		}

		if pod.IsCrashLooping() {
			report.CrashLoopingPods++
		}
	}

	for _, deployment := range deployments {
		if deployment.AvailableReplicas >= deployment.DesiredReplicas {
			report.HealthyDeployments++
		}
	}

	report.Status = StatusHealthy

	if report.ReadyNodes < report.TotalNodes || report.PendingPods > 0 || report.FailedPods > 0 ||
		report.CrashLoopingPods > 0 || report.HealthyDeployments < report.TotalDeployments {
		report.Status = StatusDegraded
	}

	return report
}
