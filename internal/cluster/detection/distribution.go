package detection

import (
	"strings"

	"github.com/markusewalker/kubedoctor/defaults/annotations"
	"github.com/markusewalker/kubedoctor/defaults/clusters"
	"github.com/markusewalker/kubedoctor/defaults/namespaces"
)

const (
	ubuntu = "ubuntu"
)

type DistributionDetector struct{}

func (d *DistributionDetector) Name() string {
	return "distribution"
}

// Detect is a function that analyzes the provided cluster snapshot and attempts to identify the
// Kubernetes distribution.
func (d *DistributionDetector) Detect(snapshot Snapshot) []Result {
	return d.DistributionDetect(snapshot)
}

// DistributionDetect is a function that analyzes the provided cluster snapshot and attempts to identify
// the Kubernetes distribution.
func (d *DistributionDetector) DistributionDetect(snapshot Snapshot) []Result {
	version := strings.ToLower(snapshot.KubernetesVersion)

	if strings.Contains(version, "+"+clusters.K3s) {
		return []Result{{
			Category:   CategoryDistribution,
			Name:       "K3s",
			Confidence: ConfidenceHigh,
			Evidence:   []string{"Kubernetes version contains the K3s signature"},
		}}
	}

	if strings.Contains(version, "+"+clusters.RKE2) {
		return []Result{{
			Category:   CategoryDistribution,
			Name:       "RKE2",
			Confidence: ConfidenceHigh,
			Evidence:   []string{"Kubernetes version contains the RKE2 signature"},
		}}
	}

	if containsNamespace(snapshot.Namespaces, namespaces.KubeSystem) && containsNamespace(snapshot.Namespaces, namespaces.Containerd) {
		for _, node := range snapshot.Nodes {
			if strings.Contains(strings.ToLower(node.OSImage), ubuntu) && node.Labels[annotations.MicroK8s] == "true" {
				return []Result{{
					Category:   CategoryDistribution,
					Name:       "MicroK8s",
					Confidence: ConfidenceMedium,
					Evidence:   []string{"MicroK8s node label detected"},
				}}
			}
		}
	}

	// Leave as the default choice if no specific distribution is detected.
	return []Result{{
		Category:   CategoryDistribution,
		Name:       "Unknown",
		Confidence: ConfidenceLow,
		Evidence:   []string{"No recognized Kubernetes distribution signature detected"},
	}}
}
