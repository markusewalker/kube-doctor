package collectors

import (
	"context"
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/models"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// CollectNodes is a function that returns all nodes in the cluster.
func CollectNodes(ctx context.Context, cs kubernetes.Interface) ([]models.Node, error) {
	list, err := cs.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("collect nodes: %w", err)
	}

	nodes := make([]models.Node, 0, len(list.Items))
	for i := range list.Items {
		nodes = append(nodes, normalizeNode(&list.Items[i]))
	}

	return nodes, nil
}

// CollectPods is a function that returns pods from the given namespace.
func CollectPods(ctx context.Context, cs kubernetes.Interface, namespace string) ([]models.Pod, error) {
	list, err := cs.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("collect pods: %w", err)
	}

	pods := make([]models.Pod, 0, len(list.Items))
	for i := range list.Items {
		pods = append(pods, normalizePod(&list.Items[i]))
	}

	return pods, nil
}

// CollectDeployments is a function that returns deployments from the given namespace.
func CollectDeployments(ctx context.Context, cs kubernetes.Interface, namespace string) ([]models.Deployment, error) {
	list, err := cs.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("collect deployments: %w", err)
	}

	deployments := make([]models.Deployment, 0, len(list.Items))
	for i := range list.Items {
		deployments = append(deployments, normalizeDeployment(&list.Items[i]))
	}

	return deployments, nil
}

// CollectReplicaSets is a function that returns replica sets from the given namespace.
func CollectReplicaSets(ctx context.Context, cs kubernetes.Interface, namespace string) ([]models.ReplicaSet, error) {
	list, err := cs.AppsV1().ReplicaSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("collect replicasets: %w", err)
	}

	replicaSets := make([]models.ReplicaSet, 0, len(list.Items))
	for i := range list.Items {
		replicaSets = append(replicaSets, normalizeReplicaSet(&list.Items[i]))
	}

	return replicaSets, nil
}
