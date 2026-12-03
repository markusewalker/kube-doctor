package rootcause_test

import (
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/rootcause"
)

func reasonOf(t *testing.T, in graph.Input, findings ...models.Finding) string {
	t.Helper()
	return only(t, analyze(in, findings...)).Reason
}

// The exact messages from a real cluster where the image name had a typo.
func TestReason_RealWorldImagePull(t *testing.T) {
	ref := graph.PodRef("ns", "p")
	containerMsg := `Back-off pulling image "rancher/mirrored-coredns-corednns:1.14.7": ErrImagePull: failed to pull and unpack image "docker.io/rancher/mirrored-coredns-corednns:1.14.7": failed to resolve reference "docker.io/rancher/mirrored-coredns-corednns:1.14.7": pull access denied, repository does not exist or may require authorization: server message: insufficient_scope: authorization failed`

	p := pod("p", "", nil, models.ContainerStatus{Name: "coredns", State: models.ContainerStateWaiting, Reason: "ImagePullBackOff", Message: containerMsg})
	events := []models.Event{warn(ref, "Failed", "Error: ImagePullBackOff"), warn(ref, "BackOff", "Back-off restarting failed container coredns")}

	got := reasonOf(t, graph.Input{Pods: []models.Pod{p}, Events: events}, podFinding("p"))
	want := `pull access denied, repository does not exist or may require authorization (image "rancher/mirrored-coredns-corednns:1.14.7")`
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestReason_ImagePullFailureKinds(t *testing.T) {
	tests := map[string]string{
		"manifest unknown: manifest unknown":                     "the image or tag was not found in the registry",
		"rpc error: not found":                                   "the image or tag was not found in the registry",
		"unauthorized: authentication required":                  "the registry rejected the credentials",
		"dial tcp: lookup registry.example.com: no such host":    "the registry host could not be resolved",
		"dial tcp 10.0.0.1:443: i/o timeout":                     "the registry could not be reached",
		"toomanyrequests: You have reached your pull rate limit": "the registry rate limit was reached",
		"invalid reference format":                               "the image name is not valid",
	}
	for msg, want := range tests {
		p := pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: "ErrImagePull", Message: msg})
		if got := reasonOf(t, graph.Input{Pods: []models.Pod{p}}, podFinding("p")); got != want {
			t.Errorf("%q: got %q, want %q", msg, got, want)
		}
	}
}

func TestReason_ImagePullDetailVariants(t *testing.T) {
	ref := graph.PodRef("ns", "p")

	// The image name is found in an event when the container message lacks it.
	p := pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: "ErrImagePull", Message: "manifest unknown"})
	got := reasonOf(t, graph.Input{Pods: []models.Pod{p}, Events: []models.Event{warn(ref, "Failed", `Failed to pull image "app:v9": manifest unknown`)}}, podFinding("p"))
	if got != `the image or tag was not found in the registry (image "app:v9")` {
		t.Errorf("got %q", got)
	}

	// Image known but the error unrecognised: still say which image.
	p = pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: "ImagePullBackOff", Message: `Back-off pulling image "x:1"`})
	if got := reasonOf(t, graph.Input{Pods: []models.Pod{p}}, podFinding("p")); got != `could not pull image "x:1"` {
		t.Errorf("got %q", got)
	}

	// Nothing extractable: empty, so the line is simply not shown.
	p = pod("p", "", nil, models.ContainerStatus{Name: "app", State: models.ContainerStateWaiting, Reason: "ImagePullBackOff", Message: "something odd"})
	if got := reasonOf(t, graph.Input{Pods: []models.Pod{p}}, podFinding("p")); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestReason_OtherKinds(t *testing.T) {
	ref := graph.PodRef("ns", "p")

	tests := []struct {
		name  string
		input graph.Input
		want  string
	}{
		{"oom", graph.Input{Pods: []models.Pod{crashing("OOMKilled", 137)}}, `container "app" was killed for exceeding its memory limit (exit code 137)`},
		{"crash", graph.Input{Pods: []models.Pod{crashing("Error", 2)}}, `container "app" exited with code 2`},
		{"crash without details", graph.Input{Pods: []models.Pod{crashing("", 0)}}, ""},
		{"insufficient", graph.Input{Pods: []models.Pod{unschedulable("0/3 nodes are available: 3 Insufficient memory.")}}, "0/3 nodes are available: 3 Insufficient memory."},
		{"taint", graph.Input{Pods: []models.Pod{unschedulable("0/3 nodes: 3 node(s) had untolerated taint")}}, "0/3 nodes: 3 node(s) had untolerated taint"},
		{"pvc", graph.Input{Pods: []models.Pod{unschedulable("pod has unbound immediate PersistentVolumeClaims")}}, "pod has unbound immediate PersistentVolumeClaims"},
		{"start failure", graph.Input{Pods: []models.Pod{starting()}, Events: []models.Event{warn(ref, "FailedMount", `MountVolume.SetUp failed for volume "cfg": configmap "cfg" not found`)}}, `MountVolume.SetUp failed for volume "cfg": configmap "cfg" not found`},
		{"readiness with probe event", graph.Input{Pods: []models.Pod{notReady()}, Events: []models.Event{warn(ref, "Unhealthy", "Readiness probe failed: HTTP probe failed with statuscode: 503")}}, "Readiness probe failed: HTTP probe failed with statuscode: 503"},
		{"readiness without events", graph.Input{Pods: []models.Pod{notReady()}}, "the pod is Running but its containers are not Ready"},
		{"node", graph.Input{Nodes: []models.Node{{Name: "n1", Conditions: []models.Condition{{Type: "Ready", Status: "Unknown", Reason: "NodeStatusUnknown", Message: "Kubelet stopped posting node status."}}}},
			Pods: []models.Pod{pod("p", "n1", nil)}}, "Ready=Unknown (NodeStatusUnknown): Kubelet stopped posting node status."},
		{"node without conditions", graph.Input{Nodes: []models.Node{{Name: "n1"}}, Pods: []models.Pod{pod("p", "n1", nil)}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reasonOf(t, tt.input, podFinding("p")); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReason_ReplicaFailure(t *testing.T) {
	in := graph.Input{ReplicaSets: []models.ReplicaSet{{Name: "rs", Namespace: "ns", Owners: owner("Deployment", "web"),
		Conditions: []models.Condition{{Type: "ReplicaFailure", Status: "True", Reason: "FailedCreate", Message: "exceeded quota: compute"}}}}}
	if got := reasonOf(t, in, depFinding("web")); got != "FailedCreate: exceeded quota: compute" {
		t.Errorf("got %q", got)
	}
}

func TestReason_MergeKeepsAReasonAndPrefersTheStrongerCause(t *testing.T) {
	ref := graph.NodeRef("n1")
	mk := func(conf models.Confidence, reason string) fixedCorrelator {
		return fixedCorrelator{{Kind: models.CauseNodeNotReady, Resource: ref, FindingIDs: []string{"a"}, Confidence: conf, Reason: reason}}
	}
	run := func(cs ...rootcause.Correlator) string {
		return only(t, rootcause.AnalyzeWith(graph.Build(graph.Input{}), nil, cs)).Reason
	}

	// A reason is never lost to an empty one, in either order.
	if run(mk(models.ConfidenceHigh, ""), mk(models.ConfidenceLow, "weak")) != "weak" || run(mk(models.ConfidenceLow, "weak"), mk(models.ConfidenceHigh, "")) != "weak" {
		t.Error("an empty reason must not erase a known one")
	}
	// The stronger assessment's reason wins.
	if run(mk(models.ConfidenceLow, "weak"), mk(models.ConfidenceHigh, "strong")) != "strong" {
		t.Error("stronger cause should supply the reason")
	}
	if strings.Contains(run(mk(models.ConfidenceHigh, "strong"), mk(models.ConfidenceLow, "weak")), "weak") {
		t.Error("weaker cause must not override a stronger one")
	}
}
