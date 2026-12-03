package diagnostics

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type Snapshot struct {
	Deployments []models.Deployment
	Events      []models.Event
	Nodes       []models.Node
	Now         time.Time
	Pods        []models.Pod
	ReplicaSets []models.ReplicaSet
}

// Graph is a function that builds the resource relationship graph for the snapshot.
func (s Snapshot) Graph() *graph.Graph {
	return graph.Build(graph.Input{
		Deployments: s.Deployments,
		Events:      s.Events,
		Nodes:       s.Nodes,
		Pods:        s.Pods,
		ReplicaSets: s.ReplicaSets,
	})
}

func (s Snapshot) Time() time.Time {
	if s.Now.IsZero() {
		return time.Now()
	}

	return s.Now
}

type Rule interface {
	ID() string
	Evaluate(snapshot Snapshot) []models.Finding
}

type Registry struct {
	rules []Rule
	ids   map[string]struct{}
}

func NewRegistry() *Registry {
	return &Registry{ids: map[string]struct{}{}}
}

// Register is a function that adds a rule. It rejects nil rules, empty IDs and duplicate IDs.
func (r *Registry) Register(rule Rule) error {
	if rule == nil {
		return errors.New("register rule: rule is nil")
	}

	id := rule.ID()

	if id == "" {
		return errors.New("register rule: rule ID is empty")
	}

	if _, dup := r.ids[id]; dup {
		return fmt.Errorf("register rule: duplicate rule ID %q", id)
	}

	r.ids[id] = struct{}{}
	r.rules = append(r.rules, rule)

	return nil
}

// IDs is a function that returns the registered rule IDs in registration order.
func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.rules))
	for _, rule := range r.rules {
		ids = append(ids, rule.ID())
	}

	return ids
}

// Run is a function that evaluates every rule and returns all findings, most severe first. Ties are ordered by
// namespace, then resource name, then rule ID so output is deterministic.
func (r *Registry) Run(snapshot Snapshot) []models.Finding {
	var findings []models.Finding

	for _, rule := range r.rules {
		for _, f := range rule.Evaluate(snapshot) {
			f.RuleID = rule.ID()
			f.ID = f.RuleID + ":" + f.Resource.Key()
			findings = append(findings, f)
		}
	}

	sort.SliceStable(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]

		switch {
		case a.Severity.Rank() != b.Severity.Rank():
			return a.Severity.Rank() > b.Severity.Rank()
		case a.Resource.Namespace != b.Resource.Namespace:
			return a.Resource.Namespace < b.Resource.Namespace
		case a.Resource.Name != b.Resource.Name:
			return a.Resource.Name < b.Resource.Name
		default:
			return a.RuleID < b.RuleID
		}
	})

	return findings
}
