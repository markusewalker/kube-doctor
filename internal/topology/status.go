package topology

import (
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/models"
)

// Status is the health of one resource in the graph.
type Status string

const (
	StatusCritical Status = "critical"
	StatusHealthy  Status = "healthy"
	StatusIdle     Status = "idle" // intentionally not running, such as a deployment scaled to zero
	StatusUnknown  Status = "unknown"
	StatusWarning  Status = "warning"
)

// level orders statuses by how much attention they need. Healthy, idle and unknown share the lowest
// level, so a finding can raise any of them but nothing is ever lowered.
func (s Status) level() int {
	switch s {
	case StatusCritical:
		return 2
	case StatusWarning:
		return 1
	default:
		return 0
	}
}

// containerErrors are waiting reasons that mean a container will not start without intervention.
var containerErrors = map[string]bool{
	"CreateContainerConfigError": true,
	"CreateContainerError":       true,
	"ErrImagePull":               true,
	"ImagePullBackOff":           true,
	"InvalidImageName":           true,
	"RunContainerError":          true,
}

// startingReasons are normal waiting reasons for a pod that is still coming up.
var startingReasons = map[string]bool{"ContainerCreating": true, "PodInitializing": true}

// podState is a function that works out a pod's health from its own state.
func podState(p models.Pod) (Status, string) {
	if p.IsCrashLooping() {
		return StatusCritical, models.ReasonCrashLoopBackOff
	}

	switch p.Phase {
	case "Failed":
		return StatusCritical, "Failed"
	case "Succeeded":
		return StatusHealthy, "Completed"
	case "Pending":
		return pendingState(p)
	case "Running":
		return runningState(p)
	default:
		return StatusUnknown, "Unknown"
	}
}

func pendingState(p models.Pod) (Status, string) {
	for _, c := range p.Conditions {
		if c.Type == "PodScheduled" && c.Status == "False" && c.Reason == "Unschedulable" {
			return StatusCritical, "Unschedulable"
		}
	}

	for _, c := range p.Containers {
		if c.State != models.ContainerStateWaiting || c.Reason == "" {
			continue
		}

		switch {
		case containerErrors[c.Reason]:
			return StatusCritical, c.Reason
		case startingReasons[c.Reason]:
			return StatusWarning, "Starting"
		default:
			return StatusWarning, c.Reason
		}
	}

	return StatusWarning, "Pending"
}

func runningState(p models.Pod) (Status, string) {
	ready := 0

	for _, c := range p.Containers {
		if c.State == models.ContainerStateWaiting && containerErrors[c.Reason] {
			return StatusCritical, c.Reason
		}

		if c.Ready {
			ready++
		}
	}

	if ready < len(p.Containers) {
		return StatusWarning, fmt.Sprintf("%d of %d containers ready", ready, len(p.Containers))
	}

	return StatusHealthy, "Running"
}

// replicaState is a function that works out the health of a deployment or replica set from its replica counts.
func replicaState(desired, available int32) (Status, string) {
	switch {
	case desired == 0:
		return StatusIdle, "Scaled to zero"
	case available >= desired:
		return StatusHealthy, fmt.Sprintf("%d of %d available", available, desired)
	case available == 0:
		return StatusCritical, fmt.Sprintf("0 of %d available", desired)
	default:
		return StatusWarning, fmt.Sprintf("%d of %d available", available, desired)
	}
}

// nodeState is a function that works out a node's health from its Ready condition.
func nodeState(n models.Node) (Status, string) {
	if n.Ready {
		return StatusHealthy, "Ready"
	}

	for _, c := range n.Conditions {
		if c.Type == "Ready" && c.Status == "Unknown" {
			return StatusWarning, "Status unknown"
		}
	}

	return StatusCritical, "Not ready"
}

// raise is a function that lifts a status to reflect the severity of findings about the resource.
// High and critical findings make it critical, medium makes it a warning, and nothing is lowered.
func raise(status Status, findings []FindingRef) Status {
	for _, f := range findings {
		var floor Status

		switch f.Severity {
		case models.SeverityCritical, models.SeverityHigh:
			floor = StatusCritical
		case models.SeverityMedium:
			floor = StatusWarning
		default:
			continue
		}

		if floor.level() > status.level() {
			status = floor
		}
	}

	return status
}
