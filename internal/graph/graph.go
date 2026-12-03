package graph

import (
	"sort"

	"github.com/markusewalker/kubedoctor/internal/models"
)

type Input struct {
	Deployments []models.Deployment
	Events      []models.Event
	Nodes       []models.Node
	Pods        []models.Pod
	ReplicaSets []models.ReplicaSet
}

type Graph struct {
	deployments map[models.ObjectRef]models.Deployment
	events      map[models.ObjectRef][]models.Event
	nodes       map[models.ObjectRef]models.Node
	owned       map[models.ObjectRef][]models.ObjectRef
	owners      map[models.ObjectRef][]models.ObjectRef
	pods        map[models.ObjectRef]models.Pod
	podsOnNode  map[string][]models.ObjectRef
	replicaSets map[models.ObjectRef]models.ReplicaSet
}

func DeploymentRef(namespace, name string) models.ObjectRef {
	return models.ObjectRef{Kind: "Deployment", Namespace: namespace, Name: name}
}

func PodRef(namespace, name string) models.ObjectRef {
	return models.ObjectRef{Kind: "Pod", Namespace: namespace, Name: name}
}

func ReplicaSetRef(namespace, name string) models.ObjectRef {
	return models.ObjectRef{Kind: "ReplicaSet", Namespace: namespace, Name: name}
}

func NodeRef(name string) models.ObjectRef {
	return models.ObjectRef{Kind: "Node", Name: name}
}

// Build is a function that indexes the input. Ownership edges are recorded from each child's owner
// references, so an owner that was not collected still groups its children.
func Build(in Input) *Graph {
	graph := &Graph{
		deployments: map[models.ObjectRef]models.Deployment{},
		events:      map[models.ObjectRef][]models.Event{},
		nodes:       map[models.ObjectRef]models.Node{},
		owned:       map[models.ObjectRef][]models.ObjectRef{},
		owners:      map[models.ObjectRef][]models.ObjectRef{},
		pods:        map[models.ObjectRef]models.Pod{},
		podsOnNode:  map[string][]models.ObjectRef{},
		replicaSets: map[models.ObjectRef]models.ReplicaSet{},
	}

	for _, deployment := range in.Deployments {
		graph.deployments[DeploymentRef(deployment.Namespace, deployment.Name)] = deployment
	}

	for _, node := range in.Nodes {
		graph.nodes[NodeRef(node.Name)] = node
	}

	for _, replicaset := range in.ReplicaSets {
		ref := ReplicaSetRef(replicaset.Namespace, replicaset.Name)
		graph.replicaSets[ref] = replicaset
		graph.link(ref, replicaset.Owners)
	}

	for _, pod := range in.Pods {
		ref := PodRef(pod.Namespace, pod.Name)
		graph.pods[ref] = pod
		graph.link(ref, pod.Owners)

		if pod.NodeName != "" {
			graph.podsOnNode[pod.NodeName] = append(graph.podsOnNode[pod.NodeName], ref)
		}
	}

	for _, event := range in.Events {
		graph.events[event.Object] = append(graph.events[event.Object], event)
	}

	for _, refs := range graph.owned {
		sortRefs(refs)
	}

	for _, refs := range graph.podsOnNode {
		sortRefs(refs)
	}

	return graph
}

func (g *Graph) link(child models.ObjectRef, owners []models.ObjectRef) {
	for _, owner := range owners {
		g.owned[owner] = append(g.owned[owner], child)
		g.owners[child] = append(g.owners[child], owner)
	}
}

func (g *Graph) Owners(ref models.ObjectRef) []models.ObjectRef {
	return append([]models.ObjectRef(nil), g.owners[ref]...)
}

func (g *Graph) Owned(ref models.ObjectRef) []models.ObjectRef {
	return append([]models.ObjectRef(nil), g.owned[ref]...)
}

// OwnerChain is a function that returns the resource's owners walking upward, nearest first (Pod -> ReplicaSet -> Deployment).
func (g *Graph) OwnerChain(ref models.ObjectRef) []models.ObjectRef {
	var chain []models.ObjectRef

	seen := map[models.ObjectRef]bool{ref: true}

	for {
		owners := g.owners[ref]
		if len(owners) == 0 || seen[owners[0]] {
			return chain
		}

		ref = owners[0]
		seen[ref] = true
		chain = append(chain, ref)
	}
}

// Descendants is a function that returns every resource transitively owned by ref.
func (g *Graph) Descendants(ref models.ObjectRef) []models.ObjectRef {
	var out []models.ObjectRef

	seen := map[models.ObjectRef]bool{ref: true}
	queue := []models.ObjectRef{ref}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for _, child := range g.owned[cur] {
			if !seen[child] {
				seen[child] = true
				out = append(out, child)
				queue = append(queue, child)
			}
		}
	}

	sortRefs(out)

	return out
}

// PodsOf is a function that returns the pods transitively owned by ref (a Deployment, ReplicaSet, DaemonSet, Job, ...).
func (g *Graph) PodsOf(ref models.ObjectRef) []models.Pod {
	var pods []models.Pod

	for _, d := range g.Descendants(ref) {
		if p, ok := g.pods[d]; ok {
			pods = append(pods, p)
		}
	}

	return pods
}

// ReplicaSetsOf is a function that returns the collected replica sets owned by ref.
func (g *Graph) ReplicaSetsOf(ref models.ObjectRef) []models.ReplicaSet {
	var out []models.ReplicaSet

	for _, child := range g.owned[ref] {
		if r, ok := g.replicaSets[child]; ok {
			out = append(out, r)
		}
	}

	return out
}

// NodeOf is a function that returns the node a pod is scheduled on.
func (g *Graph) NodeOf(pod models.Pod) (models.Node, bool) {
	if pod.NodeName == "" {
		return models.Node{}, false
	}

	n, ok := g.nodes[NodeRef(pod.NodeName)]

	return n, ok
}

// PodsOnNode is a function that returns the pods scheduled on the named node.
func (g *Graph) PodsOnNode(nodeName string) []models.Pod {
	var pods []models.Pod

	for _, ref := range g.podsOnNode[nodeName] {
		pods = append(pods, g.pods[ref])
	}

	return pods
}

// EventsFor is a function that returns the events whose involved object is ref.
func (g *Graph) EventsFor(ref models.ObjectRef) []models.Event {
	return append([]models.Event(nil), g.events[ref]...)
}

// Pod is a function that returns the collected pod for ref.
func (g *Graph) Pod(ref models.ObjectRef) (models.Pod, bool) {
	p, ok := g.pods[ref]

	return p, ok
}

// Deployment is a function that returns the collected deployment for ref.
func (g *Graph) Deployment(ref models.ObjectRef) (models.Deployment, bool) {
	d, ok := g.deployments[ref]

	return d, ok
}

func sortRefs(refs []models.ObjectRef) {
	sort.Slice(refs, func(i, j int) bool {
		a, b := refs[i], refs[j]

		switch {
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		case a.Namespace != b.Namespace:
			return a.Namespace < b.Namespace
		default:
			return a.Name < b.Name
		}
	})
}
