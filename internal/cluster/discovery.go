package cluster

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/markusewalker/kubedoctor/defaults/annotations"
	"github.com/markusewalker/kubedoctor/internal/cluster/detection"
	"github.com/markusewalker/kubedoctor/internal/models"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	NotReady = "NotReady"
	Ready    = "Ready"
	Unknown  = "Unknown"
)

// Discover is a function that retrieves and analyzes the current state of the Kubernetes cluster, returning
// detailed cluster information.
func (c *Client) Discover(ctx context.Context) (*models.ClusterInfo, error) {
	version, err := c.Clientset.Discovery().ServerVersion()
	if err != nil {
		return nil, fmt.Errorf("retrieve Kubernetes version: %w", err)
	}

	apiGroups, err := c.Clientset.Discovery().ServerGroups()
	if err != nil {
		return nil, fmt.Errorf("retrieve API groups: %w", err)
	}

	namespaces, err := c.Clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("retrieve namespaces: %w", err)
	}

	nodes, err := c.Clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("retrieve nodes: %w", err)
	}

	snapshot := detection.Snapshot{
		KubernetesVersion: version.GitVersion,
	}

	for _, group := range apiGroups.Groups {
		snapshot.APIGroups = append(snapshot.APIGroups, group.Name)
	}

	for _, namespace := range namespaces.Items {
		snapshot.Namespaces = append(snapshot.Namespaces, namespace.Name)
	}

	clusterInfo := &models.ClusterInfo{
		APIEndpoint: c.APIEndpoint,
		Context:     c.Context,
		Cluster:     c.ClusterName,
		Version:     version.GitVersion,
		Platform:    version.Platform,
		TotalNodes:  len(nodes.Items),
	}

	// Iterate over each node to collect metadata and determine readiness status.
	for _, node := range nodes.Items {
		snapshot.Nodes = append(snapshot.Nodes, detection.NodeMetadata{
			Architecture:     node.Status.NodeInfo.Architecture,
			ContainerRuntime: node.Status.NodeInfo.ContainerRuntimeVersion,
			KernelVersion:    node.Status.NodeInfo.KernelVersion,
			KubeletVersion:   node.Status.NodeInfo.KubeletVersion,
			Labels:           node.Labels,
			Name:             node.Name,
			OperatingSystem:  node.Status.NodeInfo.OperatingSystem,
			OSImage:          node.Status.NodeInfo.OSImage,
			ProviderID:       node.Spec.ProviderID,
		})

		ready := false
		status := Unknown

		for _, condition := range node.Status.Conditions {
			if condition.Type == Ready {
				switch condition.Status {
				case "True":
					status = Ready
					ready = true
				case "False":
					status = NotReady
				case "Unknown":
					status = Unknown
				}
				break
			}
		}

		clusterInfo.Nodes = append(clusterInfo.Nodes, models.NodeMetadata{
			Name:             node.Name,
			OSImage:          node.Status.NodeInfo.OSImage,
			ContainerRuntime: node.Status.NodeInfo.ContainerRuntimeVersion,
			Roles:            getNodeRoles(node.Labels),
			Status:           status,
		})

		if ready {
			clusterInfo.ReadyNodes++
		} else {
			clusterInfo.NotReadyNodes++
		}
	}

	registry := detection.NewDefaultRegistry()
	results := registry.Detect(snapshot)

	for _, result := range results {
		identification := models.Identification{
			Name:       result.Name,
			Confidence: string(result.Confidence),
			Evidence:   result.Evidence,
		}

		switch result.Category {
		case detection.CategoryDistribution:
			clusterInfo.Distribution = identification

		case detection.CategoryProvider:
			clusterInfo.Provider = identification
		}
	}

	return clusterInfo, nil
}

func getNodeRoles(labels map[string]string) string {
	var roles []string

	for label := range labels {
		if after, ok := strings.CutPrefix(label, annotations.NodeRoles); ok {
			role := after
			roles = append(roles, role)
		}
	}

	if len(roles) == 0 {
		return "worker"
	}

	sort.Strings(roles)

	return strings.Join(roles, ", ")
}
