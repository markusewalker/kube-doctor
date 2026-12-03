package topology_test

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/topology"
)

func owner(kind, name string) []models.ObjectRef {
	return []models.ObjectRef{{Kind: kind, Namespace: "shop", Name: name}}
}

func runningPod(name, node string, owners []models.ObjectRef) models.Pod {
	return models.Pod{
		Name: name, Namespace: "shop", NodeName: node, Owners: owners, Phase: "Running",
		Containers: []models.ContainerStatus{{Name: "app", Ready: true, State: models.ContainerStateRunning}},
	}
}

func crashingPod(name, node string, owners []models.ObjectRef) models.Pod {
	p := runningPod(name, node, owners)
	p.Containers = []models.ContainerStatus{{Name: "app", State: models.ContainerStateWaiting, Reason: models.ReasonCrashLoopBackOff, RestartCount: 6}}
	return p
}

// snapshot is a small cluster:
//
//	Deployment web (3 wanted, 1 available) -> ReplicaSet web-rs -> pods web-1 (crash-looping on n1), web-2, web-3 (n2)
//	Deployment cache (2 of 2)              -> ReplicaSet cache-rs -> pods cache-1, cache-2 (n2)
//	a ReplicaSet web-old with no replicas left over from a rollout
//	a pod belonging to a DaemonSet that was not collected, on n1
//	node n3, which is not ready, running pod stuck-1
func snapshot() diagnostics.Snapshot {
	return diagnostics.Snapshot{
		Nodes: []models.Node{{Name: "n1", Ready: true}, {Name: "n2", Ready: true}, {Name: "n3", Ready: false}},
		Deployments: []models.Deployment{
			{Name: "web", Namespace: "shop", DesiredReplicas: 3, AvailableReplicas: 1},
			{Name: "cache", Namespace: "shop", DesiredReplicas: 2, AvailableReplicas: 2},
		},
		ReplicaSets: []models.ReplicaSet{
			{Name: "web-rs", Namespace: "shop", DesiredReplicas: 3, AvailableReplicas: 1, Owners: owner("Deployment", "web")},
			{Name: "web-old", Namespace: "shop", DesiredReplicas: 0, Owners: owner("Deployment", "web")},
			{Name: "cache-rs", Namespace: "shop", DesiredReplicas: 2, AvailableReplicas: 2, Owners: owner("Deployment", "cache")},
		},
		Pods: []models.Pod{
			crashingPod("web-1", "n1", owner("ReplicaSet", "web-rs")),
			runningPod("web-2", "n2", owner("ReplicaSet", "web-rs")),
			runningPod("web-3", "n2", owner("ReplicaSet", "web-rs")),
			runningPod("cache-1", "n2", owner("ReplicaSet", "cache-rs")),
			runningPod("cache-2", "n2", owner("ReplicaSet", "cache-rs")),
			runningPod("agent-x", "n1", owner("DaemonSet", "agent")),
			{Name: "stuck-1", Namespace: "shop", NodeName: "n3", Phase: "Running", Containers: []models.ContainerStatus{{Name: "app", Ready: true, State: models.ContainerStateRunning}}},
		},
	}
}

func findings() []models.Finding {
	return []models.Finding{
		{ID: "deployment-unavailable:Deployment/shop/web", Severity: models.SeverityCritical, Title: "Deployment has unavailable replicas", Resource: models.ObjectRef{Kind: "Deployment", Namespace: "shop", Name: "web"}},
		{ID: "pod-crashloop:Pod/shop/web-1", Severity: models.SeverityHigh, Title: "Pod is in CrashLoopBackOff", Resource: models.ObjectRef{Kind: "Pod", Namespace: "shop", Name: "web-1"}},
	}
}

func byID(t topology.Topology) map[string]topology.Node {
	out := map[string]topology.Node{}
	for _, n := range t.Nodes {
		out[n.ID] = n
	}
	return out
}

func hasEdge(t topology.Topology, from, kind, to string) bool {
	for _, e := range t.Edges {
		if e.From == from && e.Kind == kind && e.To == to {
			return true
		}
	}
	return false
}

func ids(t topology.Topology) []string {
	out := []string{}
	for _, n := range t.Nodes {
		out = append(out, n.ID)
	}
	return out
}

// Every edge must join two nodes that are in the graph, however the graph was cut down.
func assertConsistent(t *testing.T, tp topology.Topology) {
	t.Helper()

	nodes := byID(tp)
	if len(nodes) != len(tp.Nodes) {
		t.Errorf("duplicate node IDs: %v", ids(tp))
	}

	seen := map[topology.Edge]bool{}
	for _, e := range tp.Edges {
		if _, ok := nodes[e.From]; !ok {
			t.Errorf("edge from a node that is not in the graph: %+v", e)
		}
		if _, ok := nodes[e.To]; !ok {
			t.Errorf("edge to a node that is not in the graph: %+v", e)
		}
		if seen[e] {
			t.Errorf("duplicate edge: %+v", e)
		}
		seen[e] = true
	}
}

func TestBuild_EverythingView(t *testing.T) {
	tp := topology.Build(snapshot(), findings(), topology.Options{ClusterName: "prod", View: topology.ViewAll})
	assertConsistent(t, tp)

	nodes := byID(tp)
	for _, want := range []string{"Deployment/shop/web", "Deployment/shop/cache", "ReplicaSet/shop/web-rs", "ReplicaSet/shop/cache-rs", "Pod/shop/web-1", "Pod/shop/stuck-1", "Node/n1", "Node/n2", "Node/n3"} {
		if _, ok := nodes[want]; !ok {
			t.Errorf("missing %s in %v", want, ids(tp))
		}
	}

	if tp.ClusterName != "prod" || tp.View != topology.ViewAll || tp.Omitted != 0 {
		t.Errorf("metadata: %+v", tp)
	}
}

func TestBuild_Relationships(t *testing.T) {
	tp := topology.Build(snapshot(), findings(), topology.Options{View: topology.ViewAll})

	for _, e := range [][3]string{
		{"Deployment/shop/web", topology.EdgeOwns, "ReplicaSet/shop/web-rs"},
		{"ReplicaSet/shop/web-rs", topology.EdgeOwns, "Pod/shop/web-1"},
		{"Pod/shop/web-1", topology.EdgeRunsOn, "Node/n1"},
		{"Pod/shop/web-2", topology.EdgeRunsOn, "Node/n2"},
		{"Pod/shop/stuck-1", topology.EdgeRunsOn, "Node/n3"},
	} {
		if !hasEdge(tp, e[0], e[1], e[2]) {
			t.Errorf("missing edge %v", e)
		}
	}
}

func TestBuild_LeftoverReplicaSetsAreLeftOut(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll})

	if _, ok := byID(tp)["ReplicaSet/shop/web-old"]; ok {
		t.Error("a replica set scaled to zero with no pods is rollout history, not part of the picture")
	}
}

func TestBuild_OwnersThatWereNotCollectedStillGroupTheirPods(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll})

	ds, ok := byID(tp)["DaemonSet/shop/agent"]
	if !ok {
		t.Fatalf("expected a DaemonSet node: %v", ids(tp))
	}
	if ds.Status != topology.StatusUnknown || ds.Detail == "" {
		t.Errorf("an uncollected owner has unknown health, and says why: %+v", ds)
	}
	if !hasEdge(tp, "DaemonSet/shop/agent", topology.EdgeOwns, "Pod/shop/agent-x") {
		t.Error("the pod should hang off its DaemonSet")
	}
}

func TestBuild_Statuses(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll})
	nodes := byID(tp)

	tests := []struct {
		id     string
		status topology.Status
		detail string
	}{
		{"Deployment/shop/web", topology.StatusWarning, "1 of 3 available"},
		{"Deployment/shop/cache", topology.StatusHealthy, "2 of 2 available"},
		{"ReplicaSet/shop/web-rs", topology.StatusWarning, "1 of 3 available"},
		{"Pod/shop/web-1", topology.StatusCritical, "CrashLoopBackOff"},
		{"Pod/shop/web-2", topology.StatusHealthy, "Running"},
		{"Node/n1", topology.StatusHealthy, "Ready"},
		{"Node/n3", topology.StatusCritical, "Not ready"},
	}
	for _, tt := range tests {
		n := nodes[tt.id]
		if n.Status != tt.status || n.Detail != tt.detail {
			t.Errorf("%s: got %s %q, want %s %q", tt.id, n.Status, n.Detail, tt.status, tt.detail)
		}
	}
}

func TestStatusOfEachKind(t *testing.T) {
	pod := func(mut func(*models.Pod)) models.Pod {
		p := runningPod("p", "n1", nil)
		mut(&p)
		return p
	}
	waiting := func(reason string) func(*models.Pod) {
		return func(p *models.Pod) {
			p.Phase = "Pending"
			p.Containers = []models.ContainerStatus{{Name: "app", State: models.ContainerStateWaiting, Reason: reason}}
		}
	}

	tests := []struct {
		name   string
		pod    models.Pod
		status topology.Status
		detail string
	}{
		{"running and ready", pod(func(*models.Pod) {}), topology.StatusHealthy, "Running"},
		{"completed", pod(func(p *models.Pod) { p.Phase = "Succeeded" }), topology.StatusHealthy, "Completed"},
		{"failed", pod(func(p *models.Pod) { p.Phase = "Failed" }), topology.StatusCritical, "Failed"},
		{"image pull", pod(waiting("ImagePullBackOff")), topology.StatusCritical, "ImagePullBackOff"},
		{"error pulling", pod(waiting("ErrImagePull")), topology.StatusCritical, "ErrImagePull"},
		{"bad config", pod(waiting("CreateContainerConfigError")), topology.StatusCritical, "CreateContainerConfigError"},
		{"still starting", pod(waiting("ContainerCreating")), topology.StatusWarning, "Starting"},
		{"pending", pod(func(p *models.Pod) { p.Phase = "Pending"; p.Containers = nil }), topology.StatusWarning, "Pending"},
		{"unschedulable", pod(func(p *models.Pod) {
			p.Phase = "Pending"
			p.Conditions = []models.Condition{{Type: "PodScheduled", Status: "False", Reason: "Unschedulable"}}
		}), topology.StatusCritical, "Unschedulable"},
		{"running, one container not ready", pod(func(p *models.Pod) {
			p.Containers = []models.ContainerStatus{{Name: "a", Ready: true, State: models.ContainerStateRunning}, {Name: "b", State: models.ContainerStateRunning}}
		}), topology.StatusWarning, "1 of 2 containers ready"},
		{"unknown phase", pod(func(p *models.Pod) { p.Phase = "" }), topology.StatusUnknown, "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tp := topology.Build(diagnostics.Snapshot{Pods: []models.Pod{tt.pod}}, nil, topology.Options{View: topology.ViewAll})
			n := byID(tp)["Pod/shop/p"]

			if n.Status != tt.status || n.Detail != tt.detail {
				t.Errorf("got %s %q, want %s %q", n.Status, n.Detail, tt.status, tt.detail)
			}
		})
	}
}

func TestStatusOfWorkloads(t *testing.T) {
	cases := []struct {
		desired, available int32
		status             topology.Status
		detail             string
	}{
		{3, 3, topology.StatusHealthy, "3 of 3 available"},
		{3, 5, topology.StatusHealthy, "5 of 3 available"}, // surging during a rollout is not a problem
		{3, 1, topology.StatusWarning, "1 of 3 available"},
		{3, 0, topology.StatusCritical, "0 of 3 available"},
		{0, 0, topology.StatusIdle, "Scaled to zero"},
	}

	for _, c := range cases {
		snap := diagnostics.Snapshot{Deployments: []models.Deployment{{Name: "d", Namespace: "shop", DesiredReplicas: c.desired, AvailableReplicas: c.available}}}
		n := byID(topology.Build(snap, nil, topology.Options{View: topology.ViewAll}))["Deployment/shop/d"]

		if n.Status != c.status || n.Detail != c.detail {
			t.Errorf("%d of %d: got %s %q, want %s %q", c.available, c.desired, n.Status, n.Detail, c.status, c.detail)
		}
	}
}

func TestBuild_NodeStatuses(t *testing.T) {
	snap := diagnostics.Snapshot{
		Nodes: []models.Node{
			{Name: "ready", Ready: true},
			{Name: "down", Conditions: []models.Condition{{Type: "Ready", Status: "False"}}},
			{Name: "unknown", Conditions: []models.Condition{{Type: "Ready", Status: "Unknown"}}},
			{Name: "unreported"},
		},
		Pods: []models.Pod{
			{Name: "a", Namespace: "x", NodeName: "ready", Phase: "Running"}, {Name: "b", Namespace: "x", NodeName: "down", Phase: "Running"},
			{Name: "c", Namespace: "x", NodeName: "unknown", Phase: "Running"}, {Name: "d", Namespace: "x", NodeName: "unreported", Phase: "Running"},
		},
	}
	nodes := byID(topology.Build(snap, nil, topology.Options{View: topology.ViewAll}))

	want := map[string]topology.Status{"Node/ready": topology.StatusHealthy, "Node/down": topology.StatusCritical, "Node/unknown": topology.StatusWarning, "Node/unreported": topology.StatusCritical}
	for id, status := range want {
		if nodes[id].Status != status {
			t.Errorf("%s: got %s, want %s", id, nodes[id].Status, status)
		}
	}
}

func TestBuild_FindingsAreAttachedAndRaiseTheStatus(t *testing.T) {
	// A pod that looks healthy by its own state but has a critical finding is shown as critical.
	snap := diagnostics.Snapshot{Pods: []models.Pod{runningPod("p", "", nil)}}
	f := []models.Finding{{ID: "x:Pod/shop/p", Severity: models.SeverityCritical, Title: "Something is wrong", Resource: models.ObjectRef{Kind: "Pod", Namespace: "shop", Name: "p"}}}

	n := byID(topology.Build(snap, f, topology.Options{View: topology.ViewAll}))["Pod/shop/p"]
	if n.Status != topology.StatusCritical || len(n.Findings) != 1 || n.Findings[0].Title != "Something is wrong" || n.Findings[0].Severity != models.SeverityCritical || n.Findings[0].ID != "x:Pod/shop/p" {
		t.Errorf("%+v", n)
	}

	for severity, want := range map[models.Severity]topology.Status{
		models.SeverityHigh: topology.StatusCritical, models.SeverityMedium: topology.StatusWarning,
		models.SeverityLow: topology.StatusHealthy, models.SeverityInfo: topology.StatusHealthy,
	} {
		f[0].Severity = severity
		if got := byID(topology.Build(snap, f, topology.Options{View: topology.ViewAll}))["Pod/shop/p"].Status; got != want {
			t.Errorf("a %s finding on a healthy pod: got %s, want %s", severity, got, want)
		}
	}
}

func TestBuild_FindingsNeverLowerAStatus(t *testing.T) {
	snap := diagnostics.Snapshot{Pods: []models.Pod{crashingPod("p", "", nil)}} // critical by its own state

	// A medium finding maps to "warning", which is below critical: it must not pull the status down.
	for _, severity := range []models.Severity{models.SeverityMedium, models.SeverityLow, models.SeverityInfo} {
		f := []models.Finding{{ID: "x", Severity: severity, Resource: models.ObjectRef{Kind: "Pod", Namespace: "shop", Name: "p"}}}

		if got := byID(topology.Build(snap, f, topology.Options{View: topology.ViewAll}))["Pod/shop/p"].Status; got != topology.StatusCritical {
			t.Errorf("a %s finding lowered a critical pod to %s", severity, got)
		}
	}
}

func TestBuild_FindingsView_DeploymentFindingBringsItsWholeFamily(t *testing.T) {
	tp := topology.Build(snapshot(), findings(), topology.Options{View: topology.ViewFindings})
	assertConsistent(t, tp)

	got := ids(tp)
	sort.Strings(got)
	want := []string{
		"Deployment/shop/web", "Node/n1", "Node/n2",
		"Pod/shop/web-1", "Pod/shop/web-2", "Pod/shop/web-3", "ReplicaSet/shop/web-rs",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	if tp.View != topology.ViewFindings {
		t.Errorf("view = %q", tp.View)
	}
}

func TestBuild_FindingsView_LeavesOutWhatHasNoFinding(t *testing.T) {
	nodes := byID(topology.Build(snapshot(), findings(), topology.Options{View: topology.ViewFindings}))

	for _, absent := range []string{"Deployment/shop/cache", "Pod/shop/cache-1", "Pod/shop/stuck-1", "Node/n3", "DaemonSet/shop/agent", "Pod/shop/agent-x"} {
		if _, ok := nodes[absent]; ok {
			t.Errorf("%s has nothing to do with the findings", absent)
		}
	}
}

func TestBuild_FindingsView_APodFindingShowsOnlyThatPodAndItsAncestry(t *testing.T) {
	only := findings()[1:] // the crash loop on web-1
	tp := topology.Build(snapshot(), only, topology.Options{View: topology.ViewFindings})
	assertConsistent(t, tp)

	got := ids(tp)
	sort.Strings(got)
	want := []string{"Deployment/shop/web", "Node/n1", "Pod/shop/web-1", "ReplicaSet/shop/web-rs"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestBuild_FindingsView_ADeploymentWithNoPodsIsStillShown(t *testing.T) {
	// A quota can stop a deployment from creating any pod: the picture must still show it.
	snap := diagnostics.Snapshot{
		Deployments: []models.Deployment{{Name: "web", Namespace: "shop", DesiredReplicas: 2}},
		ReplicaSets: []models.ReplicaSet{{Name: "web-rs", Namespace: "shop", DesiredReplicas: 2, Owners: owner("Deployment", "web")}},
	}
	tp := topology.Build(snap, findings()[:1], topology.Options{View: topology.ViewFindings})
	assertConsistent(t, tp)

	if got := ids(tp); strings.Join(got, ",") != "Deployment/shop/web,ReplicaSet/shop/web-rs" {
		t.Errorf("got %v", got)
	}
	if !hasEdge(tp, "Deployment/shop/web", topology.EdgeOwns, "ReplicaSet/shop/web-rs") {
		t.Error("the deployment and its replica set should be joined")
	}
}

func TestBuild_FindingsView_ANodeFindingShowsThePodsOnIt(t *testing.T) {
	f := []models.Finding{{ID: "n", Severity: models.SeverityHigh, Title: "Node down", Resource: models.ObjectRef{Kind: "Node", Name: "n3"}}}
	tp := topology.Build(snapshot(), f, topology.Options{View: topology.ViewFindings})
	assertConsistent(t, tp)

	got := ids(tp)
	sort.Strings(got)
	if strings.Join(got, ",") != "Node/n3,Pod/shop/stuck-1" {
		t.Errorf("got %v", got)
	}
}

func TestBuild_FindingsView_NoFindingsMeansAnEmptyGraph(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewFindings})

	if len(tp.Nodes) != 0 || len(tp.Edges) != 0 {
		t.Errorf("nothing is wrong, so there is nothing to explain: %v", ids(tp))
	}
}

func TestBuild_FindingsAboutResourcesThatAreGoneAreIgnored(t *testing.T) {
	f := []models.Finding{{ID: "g", Resource: models.ObjectRef{Kind: "Pod", Namespace: "shop", Name: "gone"}}}
	tp := topology.Build(snapshot(), f, topology.Options{View: topology.ViewFindings})

	if len(tp.Nodes) != 0 {
		t.Errorf("got %v", ids(tp))
	}
}

func TestBuild_DefaultViewIsFindings(t *testing.T) {
	tp := topology.Build(snapshot(), findings(), topology.Options{})

	if tp.View != topology.ViewFindings {
		t.Errorf("view = %q", tp.View)
	}
}

func manyPods(n int, ownerName string) []models.Pod {
	pods := make([]models.Pod, 0, n)
	for i := 0; i < n; i++ {
		pods = append(pods, runningPod(fmt.Sprintf("p%03d", i), "", owner("ReplicaSet", ownerName)))
	}
	return pods
}

func TestBuild_CapsHealthyPodsPerOwnerAndSaysSo(t *testing.T) {
	snap := diagnostics.Snapshot{
		ReplicaSets: []models.ReplicaSet{{Name: "rs", Namespace: "shop", DesiredReplicas: 30, AvailableReplicas: 30}},
		Pods:        manyPods(30, "rs"),
	}
	tp := topology.Build(snap, nil, topology.Options{View: topology.ViewAll, MaxPodsPerOwner: 5})
	assertConsistent(t, tp)

	pods, more := 0, topology.Node{}
	for _, n := range tp.Nodes {
		switch n.Kind {
		case "Pod":
			pods++
		case topology.KindMore:
			more = n
		}
	}

	if pods != 5 || tp.Omitted != 25 {
		t.Errorf("pods shown %d, omitted %d; want 5 and 25", pods, tp.Omitted)
	}
	if more.ID == "" || !strings.Contains(more.Name, "25") || !hasEdge(tp, "ReplicaSet/shop/rs", topology.EdgeOwns, more.ID) {
		t.Errorf("a '+25 more' node should hang off the replica set: %+v", more)
	}
}

func TestBuild_UnhealthyPodsAreNeverHiddenBehindTheCap(t *testing.T) {
	pods := manyPods(30, "rs")
	pods[27] = crashingPod("p027", "", owner("ReplicaSet", "rs")) // late in order, but it is the one that matters
	pods[29] = crashingPod("p029", "", owner("ReplicaSet", "rs"))

	snap := diagnostics.Snapshot{ReplicaSets: []models.ReplicaSet{{Name: "rs", Namespace: "shop", DesiredReplicas: 30}}, Pods: pods}
	nodes := byID(topology.Build(snap, nil, topology.Options{View: topology.ViewAll, MaxPodsPerOwner: 3}))

	for _, id := range []string{"Pod/shop/p027", "Pod/shop/p029"} {
		if _, ok := nodes[id]; !ok {
			t.Errorf("the crash-looping %s must be shown even though 30 pods exceed the cap", id)
		}
	}
}

func TestBuild_GlobalPodCap(t *testing.T) {
	snap := diagnostics.Snapshot{Pods: manyPods(50, "rs")}
	tp := topology.Build(snap, nil, topology.Options{View: topology.ViewAll, MaxPods: 10, MaxPodsPerOwner: 100})
	assertConsistent(t, tp)

	shown := 0
	for _, n := range tp.Nodes {
		if n.Kind == "Pod" {
			shown++
		}
	}
	if shown != 10 || tp.Omitted != 40 {
		t.Errorf("shown %d, omitted %d", shown, tp.Omitted)
	}
}

// When the global cap is full, the unhealthy pods must be the ones that make the cut, however late
// they come in the list. (The per-owner cap exempts them already; only the ordering protects them here.)
func TestBuild_UnhealthyPodsSurviveTheGlobalCap(t *testing.T) {
	pods := manyPods(50, "rs")
	pods[44] = crashingPod("p044", "", owner("ReplicaSet", "rs"))
	pods[49] = crashingPod("p049", "", owner("ReplicaSet", "rs"))

	nodes := byID(topology.Build(diagnostics.Snapshot{Pods: pods}, nil, topology.Options{View: topology.ViewAll, MaxPods: 5, MaxPodsPerOwner: 100}))

	for _, id := range []string{"Pod/shop/p044", "Pod/shop/p049"} {
		if _, ok := nodes[id]; !ok {
			t.Errorf("%s is crash-looping and must be shown even though 50 pods exceed a cap of 5", id)
		}
	}
}

func TestBuild_NothingOmittedWhenItAllFits(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll})

	if tp.Omitted != 0 {
		t.Errorf("omitted = %d", tp.Omitted)
	}
	for _, n := range tp.Nodes {
		if n.Kind == topology.KindMore {
			t.Errorf("no '+N more' node expected: %+v", n)
		}
	}
}

func TestBuild_IsDeterministicWhateverOrderTheInputIsIn(t *testing.T) {
	a := snapshot()
	b := snapshot()
	for i, j := 0, len(b.Pods)-1; i < j; i, j = i+1, j-1 {
		b.Pods[i], b.Pods[j] = b.Pods[j], b.Pods[i]
	}
	for i, j := 0, len(b.ReplicaSets)-1; i < j; i, j = i+1, j-1 {
		b.ReplicaSets[i], b.ReplicaSets[j] = b.ReplicaSets[j], b.ReplicaSets[i]
	}

	one, _ := json.Marshal(topology.Build(a, findings(), topology.Options{View: topology.ViewAll}))
	two, _ := json.Marshal(topology.Build(b, findings(), topology.Options{View: topology.ViewAll}))

	if string(one) != string(two) {
		t.Errorf("the same cluster produced two different graphs:\n%s\n%s", one, two)
	}
}

func TestBuild_ColumnsAreOrderedByKind(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll})

	rank := map[string]int{"Deployment": 0, "DaemonSet": 0, "ReplicaSet": 1, "Pod": 2, "Node": 3}
	last := -1
	for _, n := range tp.Nodes {
		if r := rank[n.Kind]; r < last {
			t.Errorf("%s is out of order after a rank-%d kind", n.ID, last)
		} else {
			last = r
		}
	}
}

func TestBuild_NothingIsEverNilInJSON(t *testing.T) {
	raw, err := json.Marshal(topology.Build(diagnostics.Snapshot{}, nil, topology.Options{View: topology.ViewAll, ClusterName: "c"}))
	if err != nil {
		t.Fatal(err)
	}

	for _, field := range []string{`"nodes":[]`, `"edges":[]`} {
		if !strings.Contains(string(raw), field) {
			t.Errorf("missing %s in %s", field, raw)
		}
	}

	snap := diagnostics.Snapshot{Pods: []models.Pod{runningPod("p", "", nil)}}
	raw, _ = json.Marshal(topology.Build(snap, nil, topology.Options{View: topology.ViewAll}))
	if !strings.Contains(string(raw), `"findings":[]`) {
		t.Errorf("a node with no findings should have an empty list: %s", raw)
	}
}

func TestBuild_NamespaceIsReportedAndRespectsTheSnapshot(t *testing.T) {
	tp := topology.Build(snapshot(), nil, topology.Options{View: topology.ViewAll, Namespace: "shop"})

	if tp.Namespace != "shop" {
		t.Errorf("namespace = %q", tp.Namespace)
	}
}

func TestBuild_APodOnANodeThatWasNotCollectedHasNoNodeEdge(t *testing.T) {
	snap := diagnostics.Snapshot{Pods: []models.Pod{runningPod("p", "ghost-node", nil)}}
	tp := topology.Build(snap, nil, topology.Options{View: topology.ViewAll})
	assertConsistent(t, tp)

	if len(tp.Edges) != 0 {
		t.Errorf("got %+v", tp.Edges)
	}
}
