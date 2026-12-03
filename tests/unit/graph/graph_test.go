package graph_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

func owner(kind, ns, name string) models.ObjectRef {
	return models.ObjectRef{Kind: kind, Namespace: ns, Name: name}
}

func pod(ns, name, node string, owners ...models.ObjectRef) models.Pod {
	return models.Pod{Name: name, Namespace: ns, NodeName: node, Owners: owners}
}

func names(pods []models.Pod) []string {
	out := []string{}
	for _, p := range pods {
		out = append(out, p.Namespace+"/"+p.Name)
	}

	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func fixture() *graph.Graph {
	webOld := owner("ReplicaSet", "ns", "web-old")
	webNew := owner("ReplicaSet", "ns", "web-new")
	dbRS := owner("ReplicaSet", "ns", "db-rs")

	return graph.Build(graph.Input{
		Deployments: []models.Deployment{{Name: "web", Namespace: "ns"}, {Name: "db", Namespace: "ns"}},
		Nodes:       []models.Node{{Name: "n1", Ready: true}, {Name: "n2"}},
		ReplicaSets: []models.ReplicaSet{
			{Name: "web-old", Namespace: "ns", Owners: []models.ObjectRef{owner("Deployment", "ns", "web")}},
			{Name: "web-new", Namespace: "ns", Owners: []models.ObjectRef{owner("Deployment", "ns", "web")}},
			{Name: "db-rs", Namespace: "ns", Owners: []models.ObjectRef{owner("Deployment", "ns", "db")}},
		},
		Pods: []models.Pod{
			pod("ns", "web-new-b", "n1", webNew),
			pod("ns", "web-new-a", "n2", webNew),
			pod("ns", "web-old-x", "n1", webOld),
			pod("ns", "db-1", "n1", dbRS),
			pod("kube-system", "agent-1", "n2", owner("DaemonSet", "kube-system", "agent")),
			pod("ns", "bare", ""),
		},
		Events: []models.Event{
			{Reason: "A", Object: graph.PodRef("ns", "db-1")},
			{Reason: "B", Object: graph.PodRef("ns", "db-1")},
			{Reason: "C", Object: graph.NodeRef("n1")},
		},
	})
}

func TestPodsOf_Deployment(t *testing.T) {
	g := fixture()
	got := names(g.PodsOf(graph.DeploymentRef("ns", "web")))
	want := []string{"ns/web-new-a", "ns/web-new-b", "ns/web-old-x"}

	if !equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	if got := names(g.PodsOf(graph.ReplicaSetRef("ns", "web-new"))); !equal(got, []string{"ns/web-new-a", "ns/web-new-b"}) {
		t.Errorf("replicaset pods: %v", got)
	}
}

func TestPodsOf_UncollectedOwner(t *testing.T) {
	g := fixture()
	got := names(g.PodsOf(owner("DaemonSet", "kube-system", "agent")))

	if !equal(got, []string{"kube-system/agent-1"}) {
		t.Errorf("got %v", got)
	}
}

func TestPodsOf_Unknown(t *testing.T) {
	if got := fixture().PodsOf(graph.DeploymentRef("ns", "nope")); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestOwnerChain(t *testing.T) {
	g := fixture()
	chain := g.OwnerChain(graph.PodRef("ns", "db-1"))

	if len(chain) != 2 || chain[0] != graph.ReplicaSetRef("ns", "db-rs") || chain[1] != graph.DeploymentRef("ns", "db") {
		t.Errorf("chain: %+v", chain)
	}

	if got := g.OwnerChain(graph.PodRef("ns", "bare")); len(got) != 0 {
		t.Errorf("ownerless pod chain: %+v", got)
	}

	if got := g.OwnerChain(graph.PodRef("kube-system", "agent-1")); len(got) != 1 || got[0].Kind != "DaemonSet" {
		t.Errorf("daemonset chain: %+v", got)
	}
}

func TestOwnerChain_CycleTerminates(t *testing.T) {
	a, b := owner("ReplicaSet", "ns", "a"), owner("ReplicaSet", "ns", "b")
	g := graph.Build(graph.Input{ReplicaSets: []models.ReplicaSet{
		{Name: "a", Namespace: "ns", Owners: []models.ObjectRef{b}},
		{Name: "b", Namespace: "ns", Owners: []models.ObjectRef{a}},
	}})

	if chain := g.OwnerChain(a); len(chain) != 1 || chain[0] != b {
		t.Errorf("chain: %+v", chain)
	}

	if d := g.Descendants(a); len(d) != 1 || d[0] != b {
		t.Errorf("descendants: %+v", d)
	}
}

func TestOwnersAndOwned(t *testing.T) {
	g := fixture()

	if got := g.Owners(graph.ReplicaSetRef("ns", "web-new")); len(got) != 1 || got[0] != graph.DeploymentRef("ns", "web") {
		t.Errorf("owners: %+v", got)
	}

	owned := g.Owned(graph.DeploymentRef("ns", "web"))
	if len(owned) != 2 || owned[0].Name != "web-new" || owned[1].Name != "web-old" {
		t.Errorf("owned should be sorted: %+v", owned)
	}

	owned[0].Name = "mutated"
	if g.Owned(graph.DeploymentRef("ns", "web"))[0].Name != "web-new" {
		t.Error("Owned leaked internal state")
	}
}

func TestReplicaSetsOf(t *testing.T) {
	got := fixture().ReplicaSetsOf(graph.DeploymentRef("ns", "web"))

	if len(got) != 2 || got[0].Name != "web-new" || got[1].Name != "web-old" {
		t.Errorf("got %+v", got)
	}
}

func TestNodeOf(t *testing.T) {
	g := fixture()
	n, ok := g.NodeOf(pod("ns", "p", "n1"))

	if !ok || n.Name != "n1" || !n.Ready {
		t.Errorf("got %+v, %v", n, ok)
	}

	if _, ok := g.NodeOf(pod("ns", "p", "")); ok {
		t.Error("unscheduled pod has no node")
	}

	if _, ok := g.NodeOf(pod("ns", "p", "ghost")); ok {
		t.Error("uncollected node should report not found")
	}
}

func TestPodsOnNode(t *testing.T) {
	g := fixture()

	if got := names(g.PodsOnNode("n1")); !equal(got, []string{"ns/db-1", "ns/web-new-b", "ns/web-old-x"}) {
		t.Errorf("n1: %v", got)
	}

	if got := g.PodsOnNode("none"); len(got) != 0 {
		t.Errorf("unknown node: %v", got)
	}
}

func TestEventsFor(t *testing.T) {
	g := fixture()

	if got := g.EventsFor(graph.PodRef("ns", "db-1")); len(got) != 2 || got[0].Reason != "A" || got[1].Reason != "B" {
		t.Errorf("pod events (input order): %+v", got)
	}

	if got := g.EventsFor(graph.NodeRef("n1")); len(got) != 1 || got[0].Reason != "C" {
		t.Errorf("node events: %+v", got)
	}

	if got := g.EventsFor(graph.PodRef("ns", "bare")); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDeploymentLookup(t *testing.T) {
	g := fixture()

	if d, ok := g.Deployment(graph.DeploymentRef("ns", "web")); !ok || d.Name != "web" {
		t.Errorf("got %+v, %v", d, ok)
	}

	if _, ok := g.Deployment(graph.DeploymentRef("other", "web")); ok {
		t.Error("namespace must be part of the key")
	}
}

func TestNamespaceIsolation(t *testing.T) {
	rs := func(ns string) models.ReplicaSet {
		return models.ReplicaSet{Name: "same", Namespace: ns, Owners: []models.ObjectRef{owner("Deployment", ns, "app")}}
	}
	g := graph.Build(graph.Input{
		ReplicaSets: []models.ReplicaSet{rs("a"), rs("b")},
		Pods:        []models.Pod{pod("a", "p", "", graph.ReplicaSetRef("a", "same"))},
	})

	if got := names(g.PodsOf(graph.DeploymentRef("a", "app"))); !equal(got, []string{"a/p"}) {
		t.Errorf("a: %v", got)
	}

	if got := g.PodsOf(graph.DeploymentRef("b", "app")); len(got) != 0 {
		t.Errorf("b should have no pods: %v", names(got))
	}
}

func TestEmptyGraph(t *testing.T) {
	g := graph.Build(graph.Input{})

	if len(g.PodsOf(graph.DeploymentRef("a", "b"))) != 0 || len(g.OwnerChain(graph.PodRef("a", "b"))) != 0 || len(g.PodsOnNode("n")) != 0 {
		t.Error("empty graph should answer empty")
	}
}
