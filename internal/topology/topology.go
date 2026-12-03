// Package topology builds a picture of how resources relate: which deployment owns which replica
// set, which replica set owns which pods, and which node each pod runs on. Every resource carries
// its health and the findings about it. The picture is kept small enough to read, and anything left
// out is counted, never silently dropped.
package topology

import (
	"fmt"
	"sort"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

// Views.
const (
	// ViewAll shows every deployment, replica set, node and pod (up to the caps).
	ViewAll = "all"
	// ViewFindings shows only the resources involved in findings, with their owners and nodes.
	ViewFindings = "findings"
)

// Edge kinds.
const (
	EdgeOwns   = "owns"   // a deployment owns a replica set, which owns pods
	EdgeRunsOn = "runsOn" // a pod runs on a node
)

// KindMore is the kind of the placeholder that stands for pods left out of the picture.
const KindMore = "More"

const (
	defaultMaxPods         = 200
	defaultMaxPodsPerOwner = 8
)

// FindingRef is a finding about a resource, enough to show what is wrong without another request.
type FindingRef struct {
	ID       string          `json:"id"`
	Severity models.Severity `json:"severity"`
	Title    string          `json:"title"`
}

// Node is one resource in the graph.
type Node struct {
	Detail    string       `json:"detail,omitempty"`
	Findings  []FindingRef `json:"findings"`
	ID        string       `json:"id"`
	Kind      string       `json:"kind"`
	Name      string       `json:"name"`
	Namespace string       `json:"namespace,omitempty"`
	Status    Status       `json:"status"`
}

// Edge joins two nodes.
type Edge struct {
	From string `json:"from"`
	Kind string `json:"kind"`
	To   string `json:"to"`
}

// Topology is the graph.
type Topology struct {
	ClusterName string `json:"clusterName"`
	Edges       []Edge `json:"edges"`
	Namespace   string `json:"namespace,omitempty"` // empty means all namespaces
	Nodes       []Node `json:"nodes"`
	Omitted     int    `json:"omitted"` // pods left out to keep the graph readable
	View        string `json:"view"`
}

// Options controls what Build includes.
type Options struct {
	ClusterName string
	// MaxPods caps the pods shown; zero means the default (200).
	MaxPods int
	// MaxPodsPerOwner caps the healthy pods shown under one owner; zero means the default (8).
	// Unhealthy pods are never hidden by this cap.
	MaxPodsPerOwner int
	Namespace       string
	// View is ViewFindings (the default) or ViewAll.
	View string
}

type builder struct {
	deployments map[string]models.Deployment
	edges       map[Edge]bool
	findings    map[string][]FindingRef
	g           *graph.Graph
	nodes       map[string]models.Node
	out         map[string]*Node
	replicaSets map[string]models.ReplicaSet
}

// Build is a function that builds the graph for a snapshot and the findings about it.
func Build(snapshot diagnostics.Snapshot, findings []models.Finding, opts Options) Topology {
	if opts.View != ViewAll {
		opts.View = ViewFindings
	}

	if opts.MaxPods <= 0 {
		opts.MaxPods = defaultMaxPods
	}

	if opts.MaxPodsPerOwner <= 0 {
		opts.MaxPodsPerOwner = defaultMaxPodsPerOwner
	}

	b := &builder{
		deployments: map[string]models.Deployment{},
		edges:       map[Edge]bool{},
		findings:    map[string][]FindingRef{},
		g:           snapshot.Graph(),
		nodes:       map[string]models.Node{},
		out:         map[string]*Node{},
		replicaSets: map[string]models.ReplicaSet{},
	}

	for _, d := range snapshot.Deployments {
		b.deployments[graph.DeploymentRef(d.Namespace, d.Name).Key()] = d
	}

	for _, r := range snapshot.ReplicaSets {
		b.replicaSets[graph.ReplicaSetRef(r.Namespace, r.Name).Key()] = r
	}

	for _, n := range snapshot.Nodes {
		b.nodes[graph.NodeRef(n.Name).Key()] = n
	}

	for _, f := range findings {
		key := f.Resource.Key()
		b.findings[key] = append(b.findings[key], FindingRef{ID: f.ID, Severity: f.Severity, Title: f.Title})
	}

	pods, extras := b.choose(snapshot, findings, opts.View)
	omitted, omittedByOwner := b.addPods(pods, opts)

	for _, ref := range extras {
		b.addExtra(ref)
	}

	owners := make([]string, 0, len(omittedByOwner))
	for key := range omittedByOwner {
		owners = append(owners, key)
	}

	sort.Strings(owners)

	for _, key := range owners {
		b.addMore(omittedByOwner[key].ref, omittedByOwner[key].count)
	}

	return b.result(opts, omitted)
}

// choose is a function that picks the pods to show and the other resources to show even without pods.
func (b *builder) choose(snapshot diagnostics.Snapshot, findings []models.Finding, view string) ([]models.Pod, []models.ObjectRef) {
	if view == ViewAll {
		var extras []models.ObjectRef

		for _, n := range snapshot.Nodes {
			extras = append(extras, graph.NodeRef(n.Name))
		}

		for _, d := range snapshot.Deployments {
			extras = append(extras, graph.DeploymentRef(d.Namespace, d.Name))
		}

		// A replica set that wants replicas but has no pods (for example blocked by a quota) still matters.
		for _, r := range snapshot.ReplicaSets {
			if r.DesiredReplicas > 0 {
				extras = append(extras, graph.ReplicaSetRef(r.Namespace, r.Name))
			}
		}

		return snapshot.Pods, extras
	}

	selected := map[string]models.Pod{}

	var extras []models.ObjectRef

	for _, f := range findings {
		ref := f.Resource

		switch ref.Kind {
		case "Pod":
			if p, ok := b.g.Pod(ref); ok {
				selected[ref.Key()] = p
			}

		case "Node":
			if _, ok := b.nodes[ref.Key()]; ok {
				extras = append(extras, ref)
			}

			for _, p := range b.g.PodsOnNode(ref.Name) {
				selected[graph.PodRef(p.Namespace, p.Name).Key()] = p
			}

		default: // a deployment, replica set, or another owner such as a DaemonSet
			pods := b.g.PodsOf(ref)
			if !b.collected(ref) && len(pods) == 0 {
				continue
			}

			extras = append(extras, ref)

			for _, p := range pods {
				selected[graph.PodRef(p.Namespace, p.Name).Key()] = p
			}
		}
	}

	pods := make([]models.Pod, 0, len(selected))
	for _, p := range selected {
		pods = append(pods, p)
	}

	return pods, extras
}

// collected reports whether ref is a resource that was actually collected.
func (b *builder) collected(ref models.ObjectRef) bool {
	switch ref.Kind {
	case "Deployment":
		_, ok := b.deployments[ref.Key()]

		return ok
	case "ReplicaSet":
		_, ok := b.replicaSets[ref.Key()]

		return ok
	}

	return false
}

type owned struct {
	count int
	ref   models.ObjectRef
}

type candidate struct {
	owner  models.ObjectRef
	pod    models.Pod
	status Status
}

// addPods is a function that adds the pods that fit under the caps, unhealthy ones first, and returns
// how many were left out, in total and per owner.
func (b *builder) addPods(pods []models.Pod, opts Options) (int, map[string]owned) {
	candidates := make([]candidate, 0, len(pods))

	for _, p := range pods {
		status, _ := podState(p)
		status = raise(status, b.findings[graph.PodRef(p.Namespace, p.Name).Key()])

		c := candidate{pod: p, status: status}
		if len(p.Owners) > 0 {
			c.owner = p.Owners[0]
		}

		candidates = append(candidates, c)
	}

	// Unhealthy first, so the cap can never hide the pods that matter; then by name for a stable result.
	sort.SliceStable(candidates, func(i, j int) bool {
		a, c := candidates[i], candidates[j]
		if (a.status != StatusHealthy) != (c.status != StatusHealthy) {
			return a.status != StatusHealthy
		}

		return graph.PodRef(a.pod.Namespace, a.pod.Name).Key() < graph.PodRef(c.pod.Namespace, c.pod.Name).Key()
	})

	omitted := 0
	omittedByOwner := map[string]owned{}
	shown := 0
	perOwner := map[string]int{}

	for _, c := range candidates {
		ownerKey := c.owner.Key()
		full := shown >= opts.MaxPods
		crowded := c.status == StatusHealthy && perOwner[ownerKey] >= opts.MaxPodsPerOwner

		if full || crowded {
			omitted++

			if c.owner.Name != "" {
				o := omittedByOwner[ownerKey]
				o.count++
				o.ref = c.owner
				omittedByOwner[ownerKey] = o
			}

			continue
		}

		shown++
		perOwner[ownerKey]++
		b.addPod(c.pod)
	}

	return omitted, omittedByOwner
}

// addPod is a function that adds a pod, the chain of owners above it, and the node it runs on.
func (b *builder) addPod(p models.Pod) {
	ref := graph.PodRef(p.Namespace, p.Name)
	b.include(ref)
	b.linkAncestors(ref)

	if node, ok := b.g.NodeOf(p); ok {
		nodeRef := graph.NodeRef(node.Name)
		b.include(nodeRef)
		b.link(ref, nodeRef, EdgeRunsOn)
	}
}

// linkAncestors is a function that adds the owners above ref and joins each to what it owns.
func (b *builder) linkAncestors(ref models.ObjectRef) {
	child := ref

	for _, owner := range b.g.OwnerChain(ref) {
		b.include(owner)
		b.link(owner, child, EdgeOwns)
		child = owner
	}
}

// addExtra is a function that adds a resource shown for its own sake, without needing a pod to reach it.
func (b *builder) addExtra(ref models.ObjectRef) {
	b.include(ref)
	b.linkAncestors(ref)

	if ref.Kind != "Deployment" {
		return
	}

	for _, rs := range b.g.ReplicaSetsOf(ref) {
		// A replica set scaled to zero is rollout history; it is shown only if a pod brought it in.
		if rs.DesiredReplicas == 0 && rs.AvailableReplicas == 0 {
			continue
		}

		rsRef := graph.ReplicaSetRef(rs.Namespace, rs.Name)
		b.include(rsRef)
		b.link(ref, rsRef, EdgeOwns)
	}
}

// addMore is a function that adds the "+N more pods" placeholder under an owner.
func (b *builder) addMore(owner models.ObjectRef, count int) {
	b.include(owner)
	b.linkAncestors(owner)

	id := "more:" + owner.Key()
	b.out[id] = &Node{
		Detail:    "not shown to keep the graph readable",
		Findings:  []FindingRef{},
		ID:        id,
		Kind:      KindMore,
		Name:      fmt.Sprintf("+%d more pods", count),
		Namespace: owner.Namespace,
		Status:    StatusIdle,
	}
	b.edges[Edge{From: owner.Key(), Kind: EdgeOwns, To: id}] = true
}

// include is a function that adds a resource, with its health and its findings, if it is not there yet.
func (b *builder) include(ref models.ObjectRef) {
	key := ref.Key()
	if _, ok := b.out[key]; ok {
		return
	}

	node := &Node{Findings: []FindingRef{}, ID: key, Kind: ref.Kind, Name: ref.Name, Namespace: ref.Namespace}

	switch ref.Kind {
	case "Deployment":
		if d, ok := b.deployments[key]; ok {
			node.Status, node.Detail = replicaState(d.DesiredReplicas, d.AvailableReplicas)
		} else {
			node.Status, node.Detail = StatusUnknown, "not collected"
		}

	case "ReplicaSet":
		if r, ok := b.replicaSets[key]; ok {
			node.Status, node.Detail = replicaState(r.DesiredReplicas, r.AvailableReplicas)
		} else {
			node.Status, node.Detail = StatusUnknown, "not collected"
		}

	case "Pod":
		if p, ok := b.g.Pod(ref); ok {
			node.Status, node.Detail = podState(p)
		} else {
			node.Status, node.Detail = StatusUnknown, "not collected"
		}

	case "Node":
		if n, ok := b.nodes[key]; ok {
			node.Status, node.Detail = nodeState(n)
		} else {
			node.Status, node.Detail = StatusUnknown, "not collected"
		}

	default: // an owner we do not collect, such as a DaemonSet or a Job
		node.Status, node.Detail = StatusUnknown, "not collected"
	}

	if found := b.findings[key]; len(found) > 0 {
		node.Findings = found
		node.Status = raise(node.Status, found)
	}

	b.out[key] = node
}

func (b *builder) link(from, to models.ObjectRef, kind string) {
	b.edges[Edge{From: from.Key(), Kind: kind, To: to.Key()}] = true
}

// kindRank orders the columns: owners, replica sets, pods, then nodes.
func kindRank(kind string) int {
	switch kind {
	case "ReplicaSet":
		return 1
	case "Pod", KindMore:
		return 2
	case "Node":
		return 3
	default:
		return 0
	}
}

func (b *builder) result(opts Options, omitted int) Topology {
	nodes := make([]Node, 0, len(b.out))
	for _, n := range b.out {
		nodes = append(nodes, *n)
	}

	sort.Slice(nodes, func(i, j int) bool {
		a, c := nodes[i], nodes[j]

		switch {
		case kindRank(a.Kind) != kindRank(c.Kind):
			return kindRank(a.Kind) < kindRank(c.Kind)
		case a.Namespace != c.Namespace:
			return a.Namespace < c.Namespace
		case a.Name != c.Name:
			return a.Name < c.Name
		default:
			return a.ID < c.ID
		}
	})

	edges := make([]Edge, 0, len(b.edges))
	for e := range b.edges {
		// A cut-down graph must never leave an edge pointing at something that is not in it.
		if _, ok := b.out[e.From]; !ok {
			continue
		}

		if _, ok := b.out[e.To]; !ok {
			continue
		}

		edges = append(edges, e)
	}

	sort.Slice(edges, func(i, j int) bool {
		a, c := edges[i], edges[j]
		if a.From != c.From {
			return a.From < c.From
		}

		if a.Kind != c.Kind {
			return a.Kind < c.Kind
		}

		return a.To < c.To
	})

	return Topology{
		ClusterName: opts.ClusterName,
		Edges:       edges,
		Namespace:   opts.Namespace,
		Nodes:       nodes,
		Omitted:     omitted,
		View:        opts.View,
	}
}
