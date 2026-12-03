package rootcause_test

import (
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/rootcause"
)

func owner(kind, name string) []models.ObjectRef {
	return []models.ObjectRef{{Kind: kind, Namespace: "ns", Name: name}}
}

func podFinding(name string) models.Finding {
	ref := graph.PodRef("ns", name)
	return models.Finding{ID: "pod-x:" + ref.Key(), RuleID: "pod-x", Resource: ref}
}

func depFinding(name string) models.Finding {
	ref := graph.DeploymentRef("ns", name)
	return models.Finding{ID: "deployment-unavailable:" + ref.Key(), RuleID: "deployment-unavailable", Resource: ref}
}

func warn(object models.ObjectRef, reason, msg string) models.Event {
	return models.Event{Type: models.EventTypeWarning, Reason: reason, Message: msg, Count: 3, Object: object}
}

func analyze(in graph.Input, findings ...models.Finding) []models.RootCause {
	return rootcause.Analyze(graph.Build(in), findings)
}

func only(t *testing.T, causes []models.RootCause) models.RootCause {
	t.Helper()
	if len(causes) != 1 {
		t.Fatalf("expected exactly one cause, got %+v", causes)
	}

	return causes[0]
}

func hasEvidence(c models.RootCause, sub string) bool {
	return strings.Contains(strings.Join(c.Evidence, "\n"), sub)
}

func waiting(reason, msg string) models.ContainerStatus {
	return models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: reason, Message: msg}
}

func pod(name string, node string, owners []models.ObjectRef, cs ...models.ContainerStatus) models.Pod {
	return models.Pod{Name: name, Namespace: "ns", NodeName: node, Owners: owners, Containers: cs, Phase: "Running"}
}

func TestClassify_ImagePull(t *testing.T) {
	for _, reason := range []string{"ImagePullBackOff", "ErrImagePull", "InvalidImageName"} {
		p := pod("p", "", nil, waiting(reason, "denied"))
		c := only(t, analyze(graph.Input{Pods: []models.Pod{p}, Events: []models.Event{warn(graph.PodRef("ns", "p"), "Failed", "Failed to pull image")}}, podFinding("p")))

		if c.Kind != models.CauseImagePullFailure || c.Resource != graph.PodRef("ns", "p") || c.ID != "ImagePullFailure:Pod/ns/p" {
			t.Errorf("%s: %+v", reason, c)
		}

		if !hasEvidence(c, "denied") || !hasEvidence(c, "Failed to pull image") {
			t.Errorf("%s evidence: %v", reason, c.Evidence)
		}
	}
}

func TestClassify_CrashCauses(t *testing.T) {
	crash := func(lastReason string, exit int32) models.Pod {
		return pod("p", "", nil, models.ContainerStatus{
			Name:                   "app",
			State:                  models.ContainerStateWaiting,
			Reason:                 models.ReasonCrashLoopBackOff,
			RestartCount:           6,
			LastTerminatedReason:   lastReason,
			LastTerminatedExitCode: exit,
		})
	}

	oom := only(t, analyze(graph.Input{Pods: []models.Pod{crash("OOMKilled", 137)}}, podFinding("p")))
	if oom.Kind != models.CauseOOMKilled || !hasEvidence(oom, "OOMKilled (exit code 137)") || !hasEvidence(oom, "6 restarts") {
		t.Errorf("oom: %+v", oom)
	}

	app := only(t, analyze(graph.Input{Pods: []models.Pod{crash("Error", 1)}}, podFinding("p")))
	if app.Kind != models.CauseApplicationCrash {
		t.Errorf("app crash: %+v", app)
	}
}

func TestClassify_Scheduling(t *testing.T) {
	unsched := func(msg string) models.Pod {
		p := pod("p", "", nil)
		p.Phase = "Pending"
		p.Conditions = []models.Condition{{Type: "PodScheduled", Status: "False", Reason: "Unschedulable", Message: msg}}

		return p
	}
	tests := map[string]models.CauseKind{
		"0/3 nodes are available: 3 Insufficient memory.":                               models.CauseInsufficientResources,
		"0/3 nodes are available: 3 Insufficient cpu.":                                  models.CauseInsufficientResources,
		"0/3 nodes are available: 3 node(s) had untolerated taint {x: y}.":              models.CauseSchedulingConstraint,
		"0/3 nodes are available: 3 node(s) didn't match Pod's node affinity/selector.": models.CauseSchedulingConstraint,
		"0/3 nodes are available: pod has unbound immediate PersistentVolumeClaims.":    models.CauseStorageUnavailable,
	}

	for msg, want := range tests {
		c := only(t, analyze(graph.Input{Pods: []models.Pod{unsched(msg)}, Events: []models.Event{warn(graph.PodRef("ns", "p"), "FailedScheduling", msg)}}, podFinding("p")))
		if c.Kind != want || !hasEvidence(c, msg) || !hasEvidence(c, "FailedScheduling (x3)") {
			t.Errorf("%q: got %s %v", msg, c.Kind, c.Evidence)
		}
	}
}

func TestClassify_ContainerStartFailure(t *testing.T) {
	p := pod("p", "", nil, waiting("ContainerCreating", ""))
	p.Phase = "Pending"

	// With a supporting event it is a cause; a pod that is merely starting is not.
	ev := []models.Event{warn(graph.PodRef("ns", "p"), "FailedMount", "MountVolume.SetUp failed for volume \"cfg\"")}
	c := only(t, analyze(graph.Input{Pods: []models.Pod{p}, Events: ev}, podFinding("p")))
	if c.Kind != models.CauseContainerStartFailure || !hasEvidence(c, "FailedMount") {
		t.Errorf("got %+v", c)
	}

	if got := analyze(graph.Input{Pods: []models.Pod{p}}, podFinding("p")); len(got) != 0 {
		t.Errorf("starting pod without events must not be blamed: %+v", got)
	}
}

func TestClassify_ReadinessFailure(t *testing.T) {
	p := pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning, Ready: false})
	p.Conditions = []models.Condition{{Type: "Ready", Status: "False"}}

	c := only(t, analyze(graph.Input{Pods: []models.Pod{p}, Events: []models.Event{warn(graph.PodRef("ns", "p"), "Unhealthy", "Readiness probe failed: 503")}}, podFinding("p")))
	if c.Kind != models.CauseReadinessFailure || !hasEvidence(c, "not Ready") || !hasEvidence(c, "Readiness probe failed: 503") {
		t.Errorf("got %+v", c)
	}
}

func TestClassify_HealthyPodsProduceNoCause(t *testing.T) {
	ok := pod("p", "n1", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning, Ready: true})
	ok.Conditions = []models.Condition{{Type: "Ready", Status: "True"}}

	in := graph.Input{Pods: []models.Pod{ok}, Nodes: []models.Node{{Name: "n1", Ready: true}}}
	if got := analyze(in, podFinding("p")); len(got) != 0 {
		t.Errorf("got %+v", got)
	}

	if got := analyze(in); len(got) != 0 {
		t.Errorf("no findings must mean no causes, got %+v", got)
	}
}

func TestNodeNotReady_SharedCause(t *testing.T) {
	rs := owner("ReplicaSet", "web-rs")
	in := graph.Input{
		Nodes:       []models.Node{{Name: "n1", Ready: false, Conditions: []models.Condition{{Type: "Ready", Status: "Unknown", Reason: "NodeStatusUnknown", Message: "Kubelet stopped posting status"}}}},
		ReplicaSets: []models.ReplicaSet{{Name: "web-rs", Namespace: "ns", Owners: owner("Deployment", "web")}},
		Pods: []models.Pod{
			pod("a", "n1", rs, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning}),
			pod("b", "n1", rs, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning}),
		},
	}

	c := only(t, analyze(in, depFinding("web"), podFinding("a"), podFinding("b")))

	if c.Kind != models.CauseNodeNotReady || c.Resource != graph.NodeRef("n1") || c.ID != "NodeNotReady:Node/n1" {
		t.Fatalf("cause: %+v", c)
	}

	want := []string{"deployment-unavailable:Deployment/ns/web", "pod-x:Pod/ns/a", "pod-x:Pod/ns/b"}
	if strings.Join(c.FindingIDs, ",") != strings.Join(want, ",") {
		t.Errorf("FindingIDs = %v, want %v", c.FindingIDs, want)
	}

	if !hasEvidence(c, "Kubelet stopped posting status") || !hasEvidence(c, "ns/a") || !hasEvidence(c, "ns/b") {
		t.Errorf("evidence: %v", c.Evidence)
	}

	seen := map[string]bool{}
	for _, e := range c.Evidence {
		if seen[e] {
			t.Errorf("duplicate evidence %q", e)
		}
		seen[e] = true
	}
}

func TestNodeNotReady_TakesPrecedenceOverPodSymptoms(t *testing.T) {
	p := pod("p", "n1", nil, waiting("ImagePullBackOff", ""))
	c := only(t, analyze(graph.Input{Pods: []models.Pod{p}, Nodes: []models.Node{{Name: "n1"}}}, podFinding("p")))

	if c.Kind != models.CauseNodeNotReady {
		t.Errorf("got %s", c.Kind)
	}
}

func TestDeployment_OnlyUnhealthyPodsAreBlamed(t *testing.T) {
	rs := owner("ReplicaSet", "rs")
	good := pod("good", "", rs, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning, Ready: true})
	bad := pod("bad", "", rs, waiting("ErrImagePull", "nope"))

	in := graph.Input{
		ReplicaSets: []models.ReplicaSet{{Name: "rs", Namespace: "ns", Owners: owner("Deployment", "web")}},
		Pods:        []models.Pod{good, bad},
	}

	c := only(t, analyze(in, depFinding("web")))
	if c.Resource.Name != "bad" || c.Kind != models.CauseImagePullFailure {
		t.Errorf("got %+v", c)
	}
}

func TestReplicaFailure(t *testing.T) {
	in := graph.Input{ReplicaSets: []models.ReplicaSet{{
		Name: "rs", Namespace: "ns", Owners: owner("Deployment", "web"), DesiredReplicas: 3, AvailableReplicas: 1,
		Conditions: []models.Condition{
			{Type: "ReplicaFailure", Status: "True", Reason: "FailedCreate", Message: "exceeded quota: compute"},
		},
	}}}

	c := only(t, analyze(in, depFinding("web")))
	if c.Kind != models.CauseReplicaFailure || c.Resource != graph.ReplicaSetRef("ns", "rs") {
		t.Fatalf("got %+v", c)
	}

	if !hasEvidence(c, "exceeded quota: compute") || !hasEvidence(c, "1 of 3 desired") {
		t.Errorf("evidence: %v", c.Evidence)
	}

	in.ReplicaSets[0].Conditions[0].Status = "False"
	if got := analyze(in, depFinding("web")); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestOrdering_MostExplanatoryFirst(t *testing.T) {
	rs := owner("ReplicaSet", "rs")
	in := graph.Input{
		Nodes:       []models.Node{{Name: "n1"}},
		ReplicaSets: []models.ReplicaSet{{Name: "rs", Namespace: "ns", Owners: owner("Deployment", "web")}},
		Pods: []models.Pod{
			pod("a", "n1", rs), pod("b", "n1", rs), // behind the dead node
			pod("solo", "", nil, waiting("ErrImagePull", "x")),
		},
	}

	got := analyze(in, depFinding("web"), podFinding("a"), podFinding("b"), podFinding("solo"))
	if len(got) != 2 || got[0].Kind != models.CauseNodeNotReady || got[1].Kind != models.CauseImagePullFailure {
		t.Fatalf("got %+v", got)
	}
}

func TestIgnoresFindingsOnOtherResources(t *testing.T) {
	f := models.Finding{ID: "x:Node/n1", Resource: graph.NodeRef("n1")}
	if got := analyze(graph.Input{Nodes: []models.Node{{Name: "n1"}}}, f); len(got) != 0 {
		t.Errorf("got %+v", got)
	}

	if got := analyze(graph.Input{}, podFinding("ghost")); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

type fixedCorrelator []models.RootCause

func (f fixedCorrelator) Correlate(*graph.Graph, []models.Finding) []models.RootCause { return f }

func TestAnalyzeWith_MergesAcrossCorrelators(t *testing.T) {
	ref := graph.NodeRef("n1")
	a := fixedCorrelator{{Kind: models.CauseNodeNotReady, Resource: ref, FindingIDs: []string{"b", "a"}, Evidence: []string{"e1", "e2"}, Summary: "first"}}
	b := fixedCorrelator{{Kind: models.CauseNodeNotReady, Resource: ref, FindingIDs: []string{"c", "a"}, Evidence: []string{"e2", "e3"}, Summary: "second"}}

	got := rootcause.AnalyzeWith(graph.Build(graph.Input{}), nil, []rootcause.Correlator{a, b})
	c := only(t, got)

	if strings.Join(c.FindingIDs, ",") != "a,b,c" || strings.Join(c.Evidence, ",") != "e1,e2,e3" || c.Summary != "first" {
		t.Errorf("merged: %+v", c)
	}
}

func TestRegistryStampsFindingIDs(t *testing.T) {
	registry := diagnostics.NewRegistry()
	_ = registry.Register(stubRule{})
	got := registry.Run(diagnostics.Snapshot{})

	if len(got) != 1 || got[0].ID != "stub:Pod/ns/p" {
		t.Errorf("got %+v", got)
	}
}

type stubRule struct{}

func (stubRule) ID() string { return "stub" }
func (stubRule) Evaluate(diagnostics.Snapshot) []models.Finding {
	return []models.Finding{{Resource: graph.PodRef("ns", "p")}}
}

func TestRestrictRootCauses(t *testing.T) {
	causes := []models.RootCause{
		{ID: "one", FindingIDs: []string{"a", "b"}},
		{ID: "two", FindingIDs: []string{"b"}},
		{ID: "three", FindingIDs: []string{"c"}},
	}
	got := diagnostics.RestrictRootCauses(causes, []models.Finding{{ID: "a"}, {ID: "c"}})

	if len(got) != 2 || got[0].ID != "one" || len(got[0].FindingIDs) != 1 || got[0].FindingIDs[0] != "a" || got[1].ID != "three" {
		t.Errorf("got %+v", got)
	}

	if len(causes[0].FindingIDs) != 2 {
		t.Error("input must not be mutated")
	}

	if got := diagnostics.RestrictRootCauses(causes, nil); got == nil || len(got) != 0 {
		t.Errorf("no visible findings must yield an empty, non-nil slice: %#v", got)
	}
}
