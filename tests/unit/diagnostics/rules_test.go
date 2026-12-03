package diagnostics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/diagnostics/rules"
	"github.com/markusewalker/kubedoctor/internal/models"
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func run(t *testing.T, rule diagnostics.Rule, snap diagnostics.Snapshot) []models.Finding {
	t.Helper()
	snap.Now = now
	return rule.Evaluate(snap)
}

func waitingCrash(name string, restarts int32, lastReason string, exit int32) models.ContainerStatus {
	return models.ContainerStatus{Name: name, State: models.ContainerStateWaiting, Reason: models.ReasonCrashLoopBackOff,
		RestartCount: restarts, LastTerminatedReason: lastReason, LastTerminatedExitCode: exit}
}

func running(name string, restarts int32, lastReason string, exit int32) models.ContainerStatus {
	return models.ContainerStatus{Name: name, State: models.ContainerStateRunning, Ready: true,
		RestartCount: restarts, LastTerminatedReason: lastReason, LastTerminatedExitCode: exit}
}

func podWith(name string, cs ...models.ContainerStatus) models.Pod {
	return models.Pod{Name: name, Namespace: "ns", Phase: "Running", Containers: cs}
}

func hasEvidence(f models.Finding, substr string) bool {
	for _, e := range f.Evidence {
		if strings.Contains(e, substr) {
			return true
		}
	}
	return false
}

func TestPodCrashLoop(t *testing.T) {
	tests := []struct {
		name string
		pod  models.Pod
		want models.Severity
	}{
		{"one of two crashing", podWith("p", waitingCrash("a", 5, "Error", 1), running("b", 0, "", 0)), models.SeverityHigh},
		{"all containers crashing", podWith("p", waitingCrash("a", 5, "Error", 1), waitingCrash("b", 5, "Error", 1)), models.SeverityCritical},
		{"oom killed", podWith("p", waitingCrash("a", 5, "OOMKilled", 137), running("b", 0, "", 0)), models.SeverityCritical},
		{"healthy", podWith("p", running("a", 0, "", 0)), models.Severity("")},
		{"waiting for other reason", podWith("p", models.ContainerStatus{State: models.ContainerStateWaiting, Reason: "ImagePullBackOff"}), models.Severity("")},
		{"recovered", podWith("p", running("a", 9, "Error", 1)), models.Severity("")},
		{"no containers", podWith("p"), models.Severity("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, &rules.PodCrashLoop{}, diagnostics.Snapshot{Pods: []models.Pod{tt.pod}})
			if tt.want == models.Severity("") {
				if len(got) != 0 {
					t.Fatalf("expected no findings, got %+v", got)
				}

				return
			}

			if len(got) != 1 || got[0].Severity != tt.want {
				t.Fatalf("got %+v, want severity %s", got, tt.want)
			}

			if got[0].Resource != (models.ObjectRef{Kind: "Pod", Name: "p", Namespace: "ns"}) {
				t.Errorf("resource: %+v", got[0].Resource)
			}
		})
	}
}

func TestPodCrashLoop_Evidence(t *testing.T) {
	pod := podWith("p", waitingCrash("app", 7, "OOMKilled", 137))
	events := []models.Event{
		{Type: "Warning", Reason: "BackOff", Message: "Back-off restarting", Count: 12, Object: models.ObjectRef{Kind: "Pod", Name: "p", Namespace: "ns"}},
		{Type: "Warning", Reason: "Other", Object: models.ObjectRef{Kind: "Pod", Name: "other", Namespace: "ns"}},
	}

	got := run(t, &rules.PodCrashLoop{}, diagnostics.Snapshot{Pods: []models.Pod{pod}, Events: events})

	if !hasEvidence(got[0], `"app"`) || !hasEvidence(got[0], "7 restarts") || !hasEvidence(got[0], "OOMKilled (exit code 137)") {
		t.Errorf("container evidence missing: %v", got[0].Evidence)
	}

	if !hasEvidence(got[0], "BackOff (x12)") || hasEvidence(got[0], "Other") {
		t.Errorf("event evidence wrong: %v", got[0].Evidence)
	}
}

func TestPodRestarts(t *testing.T) {
	tests := []struct {
		name string
		pod  models.Pod
		want bool
	}{
		{"recovered after crashes", podWith("p", running("a", 3, "Error", 1)), true},
		{"below threshold", podWith("p", running("a", 2, "Error", 1)), false},
		{"restarts were clean exits", podWith("p", running("a", 10, "Completed", 0)), false},
		{"pod still crash looping is left to crashloop rule", podWith("p", running("a", 5, "Error", 1), waitingCrash("b", 5, "Error", 1)), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, &rules.PodRestarts{}, diagnostics.Snapshot{Pods: []models.Pod{tt.pod}})
			if (len(got) == 1) != tt.want || len(got) > 1 {
				t.Fatalf("got %+v, want finding=%v", got, tt.want)
			}

			if tt.want && got[0].Severity != models.SeverityLow {
				t.Errorf("severity = %s", got[0].Severity)
			}
		})
	}
}

func pending(created time.Time, conds ...models.Condition) models.Pod {
	return models.Pod{Name: "p", Namespace: "ns", Phase: "Pending", CreationTime: created, Conditions: conds}
}

var unsched = models.Condition{Type: "PodScheduled", Status: "False", Reason: "Unschedulable", Message: "0/3 nodes available: insufficient memory"}

func TestPodPending_Unschedulable(t *testing.T) {
	events := []models.Event{{Type: "Warning", Reason: "FailedScheduling", Count: 2, Message: "0/3 nodes", Object: models.ObjectRef{Kind: "Pod", Name: "p", Namespace: "ns"}}}
	got := run(t, &rules.PodPending{}, diagnostics.Snapshot{Pods: []models.Pod{pending(now, unsched)}, Events: events})

	if len(got) != 1 || got[0].Severity != models.SeverityHigh {
		t.Fatalf("got %+v", got)
	}

	if !hasEvidence(got[0], "insufficient memory") || !hasEvidence(got[0], "FailedScheduling (x2)") {
		t.Errorf("evidence: %v", got[0].Evidence)
	}
}

func TestPodPending_GracePeriod(t *testing.T) {
	waiting := pending(now.Add(-6 * time.Minute))
	waiting.Containers = []models.ContainerStatus{{Name: "c", State: models.ContainerStateWaiting, Reason: "ImagePullBackOff", Message: "pull failed"}}

	tests := []struct {
		name string
		pod  models.Pod
		want bool
	}{
		{"older than grace", waiting, true},
		{"exactly at grace", pending(now.Add(-timeout.FiveMinuteTimeout)), true},
		{"just under grace", pending(now.Add(-timeout.FiveMinuteTimeout + time.Second)), false},
		{"new pod", pending(now), false},
		{"unknown creation time", pending(time.Time{}), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, &rules.PodPending{}, diagnostics.Snapshot{Pods: []models.Pod{tt.pod}})
			if (len(got) == 1) != tt.want {
				t.Fatalf("got %+v, want finding=%v", got, tt.want)
			}

			if tt.want && got[0].Severity != models.SeverityMedium {
				t.Errorf("severity = %s", got[0].Severity)
			}
		})
	}

	got := run(t, &rules.PodPending{}, diagnostics.Snapshot{Pods: []models.Pod{waiting}})
	if !hasEvidence(got[0], "ImagePullBackOff") || !hasEvidence(got[0], "6m0s") {
		t.Errorf("evidence: %v", got[0].Evidence)
	}
}

func TestPodPending_IgnoresNonPending(t *testing.T) {
	pod := pending(now.Add(-time.Hour), unsched)
	pod.Phase = "Running"

	if got := run(t, &rules.PodPending{}, diagnostics.Snapshot{Pods: []models.Pod{pod}}); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDeploymentUnavailable(t *testing.T) {
	deadline := models.Condition{Type: "Progressing", Status: "False", Reason: "ProgressDeadlineExceeded", Message: "deadline exceeded"}

	tests := []struct {
		name string
		dep  models.Deployment
		want models.Severity
	}{
		{"none available", models.Deployment{DesiredReplicas: 3}, models.SeverityCritical},
		{"partially available", models.Deployment{DesiredReplicas: 3, AvailableReplicas: 2}, models.SeverityMedium},
		{"partial with deadline exceeded", models.Deployment{DesiredReplicas: 3, AvailableReplicas: 2, Conditions: []models.Condition{deadline}}, models.SeverityHigh},
		{"none available with deadline stays critical", models.Deployment{DesiredReplicas: 3, Conditions: []models.Condition{deadline}}, models.SeverityCritical},
		{"fully available", models.Deployment{DesiredReplicas: 3, AvailableReplicas: 3}, ""},
		{"scaled to zero", models.Deployment{DesiredReplicas: 0}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.dep.Name, tt.dep.Namespace = "d", "ns"
			got := run(t, &rules.DeploymentUnavailable{}, diagnostics.Snapshot{Deployments: []models.Deployment{tt.dep}})

			if tt.want == "" {
				if len(got) != 0 {
					t.Fatalf("got %+v", got)
				}

				return
			}

			if len(got) != 1 || got[0].Severity != tt.want {
				t.Fatalf("got %+v, want %s", got, tt.want)
			}

			if got[0].Resource != (models.ObjectRef{Kind: "Deployment", Name: "d", Namespace: "ns"}) {
				t.Errorf("resource: %+v", got[0].Resource)
			}
		})
	}
}

func TestDeploymentUnavailable_Evidence(t *testing.T) {
	deployment := models.Deployment{Name: "d", DesiredReplicas: 3, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1,
		Conditions: []models.Condition{
			{Type: "Progressing", Status: "False", Reason: "ProgressDeadlineExceeded", Message: "took too long"},
			{Type: "Available", Status: "False", Message: "minimum replicas unavailable"},
		}}
	got := run(t, &rules.DeploymentUnavailable{}, diagnostics.Snapshot{Deployments: []models.Deployment{deployment}})

	for _, want := range []string{"desired=3 updated=1 ready=1 available=1", "took too long", "minimum replicas unavailable"} {
		if !hasEvidence(got[0], want) {
			t.Errorf("missing %q in %v", want, got[0].Evidence)
		}
	}
}

func TestDefaultRegistry(t *testing.T) {
	registry := rules.NewDefaultRegistry()
	want := map[string]bool{
		"pod-crashloop":          true,
		"pod-restarts":           true,
		"pod-pending":            true,
		"deployment-unavailable": true,
	}

	for _, id := range registry.IDs() {
		delete(want, id)
	}

	if len(want) != 0 {
		t.Errorf("missing rules: %v", want)
	}

	snap := diagnostics.Snapshot{
		Now:         now,
		Pods:        []models.Pod{podWith("crash", waitingCrash("a", 5, "OOMKilled", 137)), pending(now, unsched)},
		Deployments: []models.Deployment{{Name: "d", Namespace: "ns", DesiredReplicas: 2}},
	}

	got := registry.Run(snap)
	if len(got) != 3 || got[0].Severity != models.SeverityCritical || got[2].Severity != models.SeverityHigh {
		t.Fatalf("unexpected findings: %+v", got)
	}

	for _, finding := range got {
		if finding.RuleID == "" || len(finding.Evidence) == 0 {
			t.Errorf("finding missing rule ID or evidence: %+v", finding)
		}
	}
}

func TestSnapshotTime(t *testing.T) {
	if got := (diagnostics.Snapshot{Now: now}).Time(); !got.Equal(now) {
		t.Errorf("got %v", got)
	}

	if got := (diagnostics.Snapshot{}).Time(); time.Since(got) > time.Minute {
		t.Errorf("zero Now should fall back to the current time, got %v", got)
	}
}
