package rootcause_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/rootcause"
)

func TestConfidenceRank(t *testing.T) {
	if models.ConfidenceHigh.Rank() <= models.ConfidenceMedium.Rank() || models.ConfidenceMedium.Rank() <= models.ConfidenceLow.Rank() || models.ConfidenceLow.Rank() <= models.Confidence("").Rank() {
		t.Error("expected high > medium > low > unknown")
	}
}

func crashing(lastReason string, exit int32) models.Pod {
	return pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: models.ReasonCrashLoopBackOff,
		RestartCount: 4, LastTerminatedReason: lastReason, LastTerminatedExitCode: exit})
}

func unschedulable(msg string) models.Pod {
	p := pod("p", "", nil)
	p.Phase = "Pending"
	p.Conditions = []models.Condition{{Type: "PodScheduled", Status: "False", Reason: "Unschedulable", Message: msg}}
	return p
}

func notReady() models.Pod {
	p := pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateRunning})
	p.Conditions = []models.Condition{{Type: "Ready", Status: "False"}}
	return p
}

func starting() models.Pod {
	p := pod("p", "", nil, waiting("ContainerCreating", ""))
	p.Phase = "Pending"

	return p
}

func TestConfidenceByScenario(t *testing.T) {
	ref := graph.PodRef("ns", "p")

	tests := []struct {
		name  string
		input graph.Input
		kind  models.CauseKind
		want  models.Confidence
	}{
		{"image pull with pull events", graph.Input{Pods: []models.Pod{pod("p", "", nil, waiting("ErrImagePull", "denied"))},
			Events: []models.Event{warn(ref, "Failed", "Failed to pull image \"x\"")}}, models.CauseImagePullFailure, models.ConfidenceHigh},
		{"image pull without events", graph.Input{Pods: []models.Pod{pod("p", "", nil, waiting("ImagePullBackOff", ""))}}, models.CauseImagePullFailure, models.ConfidenceMedium},
		{"oom killed", graph.Input{Pods: []models.Pod{crashing("OOMKilled", 137)}}, models.CauseOOMKilled, models.ConfidenceHigh},
		{"crash with exit code", graph.Input{Pods: []models.Pod{crashing("Error", 1)}}, models.CauseApplicationCrash, models.ConfidenceMedium},
		{"crash without termination details", graph.Input{Pods: []models.Pod{crashing("", 0)}}, models.CauseApplicationCrash, models.ConfidenceLow},
		{"insufficient resources", graph.Input{Pods: []models.Pod{unschedulable("0/3 nodes: 3 Insufficient cpu.")}}, models.CauseInsufficientResources, models.ConfidenceHigh},
		{"unbound pvc", graph.Input{Pods: []models.Pod{unschedulable("pod has unbound immediate PersistentVolumeClaims")}}, models.CauseStorageUnavailable, models.ConfidenceHigh},
		{"unidentified scheduling constraint", graph.Input{Pods: []models.Pod{unschedulable("0/3 nodes: 3 node(s) had untolerated taint")}}, models.CauseSchedulingConstraint, models.ConfidenceMedium},
		{"start failure", graph.Input{Pods: []models.Pod{starting()}, Events: []models.Event{warn(ref, "FailedMount", "mount failed")}}, models.CauseContainerStartFailure, models.ConfidenceMedium},
		{"readiness with probe events", graph.Input{Pods: []models.Pod{notReady()}, Events: []models.Event{warn(ref, "Unhealthy", "Readiness probe failed")}}, models.CauseReadinessFailure, models.ConfidenceHigh},
		{"readiness without events", graph.Input{Pods: []models.Pod{notReady()}}, models.CauseReadinessFailure, models.ConfidenceLow},
		{"node with Ready condition", graph.Input{Nodes: []models.Node{{Name: "n1", Conditions: []models.Condition{{Type: "Ready", Status: "Unknown"}}}},
			Pods: []models.Pod{pod("p", "n1", nil)}}, models.CauseNodeNotReady, models.ConfidenceHigh},
		{"node without conditions", graph.Input{Nodes: []models.Node{{Name: "n1"}}, Pods: []models.Pod{pod("p", "n1", nil)}}, models.CauseNodeNotReady, models.ConfidenceMedium},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := only(t, analyze(tt.input, podFinding("p")))
			if c.Kind != tt.kind || c.Confidence != tt.want {
				t.Errorf("got %s/%s (%s), want %s/%s", c.Kind, c.Confidence, c.ConfidenceReason, tt.kind, tt.want)
			}

			if c.ConfidenceReason == "" {
				t.Error("every cause must explain its confidence")
			}
		})
	}
}

func TestConfidence_ReplicaFailureIsHigh(t *testing.T) {
	in := graph.Input{ReplicaSets: []models.ReplicaSet{
		{
			Name:      "rs",
			Namespace: "ns", Owners: owner("Deployment", "web"),
			Conditions: []models.Condition{{Type: "ReplicaFailure",
				Status:  "True",
				Reason:  "FailedCreate",
				Message: "quota",
			}}}}}

	if c := only(t, analyze(in, depFinding("web"))); c.Confidence != models.ConfidenceHigh || c.ConfidenceReason == "" {
		t.Errorf("got %+v", c)
	}
}

func TestImagePull_IgnoresUnrelatedBackOffEvents(t *testing.T) {
	ref := graph.PodRef("ns", "p")
	events := []models.Event{
		warn(ref, "BackOff", "Back-off restarting failed container coredns in pod p_ns(uid)"),
		warn(ref, "BackOff", "Back-off pulling image \"x:1\""),
		warn(ref, "Failed", "Error: ImagePullBackOff"),
		warn(ref, "Failed", "Failed to pull image \"x:1\": pull access denied"),
		warn(ref, "Failed", "Error: failed to create containerd task"),
	}

	c := only(t, analyze(graph.Input{Pods: []models.Pod{pod("p", "", nil, waiting("ErrImagePull", "denied"))}, Events: events}, podFinding("p")))

	for _, unwanted := range []string{"restarting failed container", "containerd task"} {
		if hasEvidence(c, unwanted) {
			t.Errorf("unrelated event %q leaked into evidence: %v", unwanted, c.Evidence)
		}
	}

	for _, wanted := range []string{"Back-off pulling image", "ImagePullBackOff", "pull access denied"} {
		if !hasEvidence(c, wanted) {
			t.Errorf("missing %q in evidence: %v", wanted, c.Evidence)
		}
	}

	if c.Confidence != models.ConfidenceHigh {
		t.Errorf("confidence = %s", c.Confidence)
	}
}

func TestImagePull_OnlyUnrelatedEventsDoNotRaiseConfidence(t *testing.T) {
	ref := graph.PodRef("ns", "p")
	events := []models.Event{warn(ref, "BackOff", "Back-off restarting failed container app")}

	c := only(t, analyze(graph.Input{Pods: []models.Pod{pod("p", "", nil, waiting("ErrImagePull", "x"))}, Events: events}, podFinding("p")))
	if c.Confidence != models.ConfidenceMedium {
		t.Errorf("an unrelated event must not corroborate: got %s", c.Confidence)
	}
}

func TestMerge_KeepsStrongestConfidence(t *testing.T) {
	ref := graph.NodeRef("n1")
	weak := fixedCorrelator{
		{
			Kind:             models.CauseNodeNotReady,
			Resource:         ref,
			FindingIDs:       []string{"a"},
			Confidence:       models.ConfidenceLow,
			ConfidenceReason: "weak",
		}}
	strong := fixedCorrelator{
		{
			Kind:             models.CauseNodeNotReady,
			Resource:         ref,
			FindingIDs:       []string{"b"},
			Confidence:       models.ConfidenceHigh,
			ConfidenceReason: "strong",
		}}

	for name, cs := range map[string][]rootcause.Correlator{"weak first": {weak, strong}, "strong first": {strong, weak}} {
		c := only(t, rootcause.AnalyzeWith(graph.Build(graph.Input{}), nil, cs))
		if c.Confidence != models.ConfidenceHigh || c.ConfidenceReason != "strong" {
			t.Errorf("%s: got %s (%s)", name, c.Confidence, c.ConfidenceReason)
		}
	}
}

func TestOrdering_ConfidenceBreaksTiesBetweenEquallyExplanatoryCauses(t *testing.T) {
	low := fixedCorrelator{
		{
			Kind:       models.CauseApplicationCrash,
			Resource:   graph.PodRef("ns", "a"),
			FindingIDs: []string{"f1"},
			Confidence: models.ConfidenceLow,
		}}

	high := fixedCorrelator{
		{
			Kind:       models.CauseOOMKilled,
			Resource:   graph.PodRef("ns", "b"),
			FindingIDs: []string{"f2"},
			Confidence: models.ConfidenceHigh,
		}}

	got := rootcause.AnalyzeWith(graph.Build(graph.Input{}), nil, []rootcause.Correlator{low, high})
	if len(got) != 2 || got[0].Kind != models.CauseOOMKilled {
		t.Errorf("got %+v", got)
	}

	many := fixedCorrelator{{Kind: models.CauseApplicationCrash, Resource: graph.PodRef("ns", "c"), FindingIDs: []string{"f1", "f2"}, Confidence: models.ConfidenceLow}}
	got = rootcause.AnalyzeWith(graph.Build(graph.Input{}), nil, []rootcause.Correlator{high, many})
	if got[0].Kind != models.CauseApplicationCrash {
		t.Errorf("got %+v", got)
	}
}
