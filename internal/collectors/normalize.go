package collectors

import (
	"github.com/markusewalker/kubedoctor/internal/models"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
)

func normalizeNode(n *corev1.Node) models.Node {
	node := models.Node{
		Name:          n.Name,
		Unschedulable: n.Spec.Unschedulable,
	}

	for _, c := range n.Status.Conditions {
		node.Conditions = append(node.Conditions, models.Condition{
			Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message,
		})

		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
			node.Ready = true
		}
	}

	return node
}

func normalizePod(p *corev1.Pod) models.Pod {
	pod := models.Pod{
		CreationTime: p.CreationTimestamp.Time,
		Name:         p.Name,
		Namespace:    p.Namespace,
		NodeName:     p.Spec.NodeName,
		Phase:        string(p.Status.Phase),
	}

	for _, c := range p.Status.Conditions {
		pod.Conditions = append(pod.Conditions, models.Condition{
			Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message,
		})
	}

	for _, o := range p.OwnerReferences {
		pod.Owners = append(pod.Owners, models.ObjectRef{Kind: o.Kind, Name: o.Name, Namespace: p.Namespace})
	}

	for _, cs := range p.Status.ContainerStatuses {
		pod.Containers = append(pod.Containers, normalizeContainer(cs))
	}

	return pod
}

func normalizeContainer(cs corev1.ContainerStatus) models.ContainerStatus {
	c := models.ContainerStatus{
		Name:         cs.Name,
		Ready:        cs.Ready,
		RestartCount: cs.RestartCount,
	}

	switch {
	case cs.State.Waiting != nil:
		c.State = models.ContainerStateWaiting
		c.Reason = cs.State.Waiting.Reason
		c.Message = cs.State.Waiting.Message
	case cs.State.Terminated != nil:
		c.State = models.ContainerStateTerminated
		c.Reason = cs.State.Terminated.Reason
		c.Message = cs.State.Terminated.Message
	case cs.State.Running != nil:
		c.State = models.ContainerStateRunning
	}

	if t := cs.LastTerminationState.Terminated; t != nil {
		c.LastTerminatedReason = t.Reason
		c.LastTerminatedExitCode = t.ExitCode
	}

	return c
}

func normalizeDeployment(d *appsv1.Deployment) models.Deployment {
	desired := int32(1)
	if d.Spec.Replicas != nil {
		desired = *d.Spec.Replicas
	}

	dep := models.Deployment{
		AvailableReplicas: d.Status.AvailableReplicas,
		DesiredReplicas:   desired,
		Name:              d.Name,
		Namespace:         d.Namespace,
		ReadyReplicas:     d.Status.ReadyReplicas,
		UpdatedReplicas:   d.Status.UpdatedReplicas,
	}

	for _, c := range d.Status.Conditions {
		dep.Conditions = append(dep.Conditions, models.Condition{
			Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message,
		})
	}

	return dep
}

func normalizeReplicaSet(r *appsv1.ReplicaSet) models.ReplicaSet {
	desired := int32(1) // Kubernetes defaults spec.replicas to 1
	if r.Spec.Replicas != nil {
		desired = *r.Spec.Replicas
	}

	rs := models.ReplicaSet{
		AvailableReplicas: r.Status.AvailableReplicas,
		DesiredReplicas:   desired,
		Name:              r.Name,
		Namespace:         r.Namespace,
		ReadyReplicas:     r.Status.ReadyReplicas,
	}

	for _, o := range r.OwnerReferences {
		rs.Owners = append(rs.Owners, models.ObjectRef{Kind: o.Kind, Name: o.Name, Namespace: r.Namespace})
	}

	for _, c := range r.Status.Conditions {
		rs.Conditions = append(rs.Conditions, models.Condition{
			Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: c.Message,
		})
	}

	return rs
}
