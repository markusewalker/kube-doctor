package rules

import (
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

// NewDefaultRegistry is a function that returns a registry containing every built-in rule.
func NewDefaultRegistry() *diagnostics.Registry {
	registry := diagnostics.NewRegistry()

	for _, rule := range []diagnostics.Rule{
		&PodCrashLoop{},
		&PodRestarts{},
		&PodPending{},
		&DeploymentUnavailable{},
	} {
		err := registry.Register(rule)
		if err != nil {
			panic(err)
		}
	}

	return registry
}

// podRef returns an ObjectRef for the given Pod.
func podRef(p models.Pod) models.ObjectRef {
	return models.ObjectRef{Kind: "Pod", Name: p.Name, Namespace: p.Namespace}
}

// eventsFor returns the warning events about the given object.
func eventsFor(events []models.Event, ref models.ObjectRef) []models.Event {
	var out []models.Event

	for _, e := range events {
		if e.Type == models.EventTypeWarning && e.Object.Kind == ref.Kind &&
			e.Object.Name == ref.Name && e.Object.Namespace == ref.Namespace {
			out = append(out, e)
		}
	}

	return out
}
