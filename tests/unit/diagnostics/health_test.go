package diagnostics_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

func node(ready bool) models.Node { return models.Node{Ready: ready} }

func pod(phase string, restarts ...int32) models.Pod {
	p := models.Pod{Phase: phase}
	for _, r := range restarts {
		p.Containers = append(p.Containers, models.ContainerStatus{RestartCount: r})
	}

	return p
}

func crashing() models.Pod {
	return models.Pod{
		Phase: "Running",
		Containers: []models.ContainerStatus{
			{
				State:        models.ContainerStateWaiting,
				Reason:       models.ReasonCrashLoopBackOff,
				RestartCount: 4,
			},
		}}
}

func dep(desired, available int32) models.Deployment {
	return models.Deployment{DesiredReplicas: desired, AvailableReplicas: available}
}

func TestAssessHealth_Healthy(t *testing.T) {
	r := diagnostics.AssessHealth("c",
		[]models.Node{node(true)},
		[]models.Pod{pod("Running", 0), pod("Succeeded")},
		[]models.Deployment{dep(2, 2), dep(1, 1)})

	if r.Status != diagnostics.StatusHealthy {
		t.Errorf("status = %s", r.Status)
	}

	if r.ClusterName != "c" || r.TotalNodes != 1 || r.ReadyNodes != 1 || r.TotalPods != 2 ||
		r.RunningPods != 1 || r.TotalDeployments != 2 || r.HealthyDeployments != 2 {
		t.Errorf("unexpected report: %+v", r)
	}
}

func TestAssessHealth_Empty(t *testing.T) {
	if r := diagnostics.AssessHealth("c", nil, nil, nil); r.Status != diagnostics.StatusHealthy {
		t.Errorf("empty cluster status = %s", r.Status)
	}
}

func TestAssessHealth_Degraded(t *testing.T) {
	ok := []models.Node{node(true)}
	tests := []struct {
		name  string
		nodes []models.Node
		pods  []models.Pod
		deps  []models.Deployment
	}{
		{"node not ready", []models.Node{node(false)}, nil, nil},
		{"pending", ok, []models.Pod{pod("Pending")}, nil},
		{"failed", ok, []models.Pod{pod("Failed")}, nil},
		{"crash looping", ok, []models.Pod{crashing()}, nil},
		{"deployment short", ok, nil, []models.Deployment{dep(3, 2)}},
		{"deployment zero available", ok, nil, []models.Deployment{dep(1, 0)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if r := diagnostics.AssessHealth("c", tt.nodes, tt.pods, tt.deps); r.Status != diagnostics.StatusDegraded {
				t.Errorf("status = %s, want Degraded", r.Status)
			}
		})
	}
}

func TestAssessHealth_RestartingPodCountedOnce(t *testing.T) {
	r := diagnostics.AssessHealth("c", nil, []models.Pod{pod("Running", 1, 1, 1)}, nil)
	if r.RestartingPods != 1 {
		t.Errorf("RestartingPods = %d, want 1", r.RestartingPods)
	}
}

func TestAssessHealth_RestartsAloneDoNotDegrade(t *testing.T) {
	r := diagnostics.AssessHealth("c", []models.Node{node(true)}, []models.Pod{pod("Running", 5)}, nil)
	if r.Status != diagnostics.StatusHealthy || r.RestartingPods != 1 || r.CrashLoopingPods != 0 {
		t.Errorf("unexpected report: %+v", r)
	}
}

func TestAssessHealth_CrashLoopingCountedOncePerPod(t *testing.T) {
	p := crashing()
	p.Containers = append(p.Containers, p.Containers[0])
	if r := diagnostics.AssessHealth("c", nil, []models.Pod{p}, nil); r.CrashLoopingPods != 1 {
		t.Errorf("CrashLoopingPods = %d, want 1", r.CrashLoopingPods)
	}
}
