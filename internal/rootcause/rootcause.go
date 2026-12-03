package rootcause

import (
	"sort"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type Correlator interface {
	Correlate(g *graph.Graph, findings []models.Finding) []models.RootCause
}

func DefaultCorrelators() []Correlator {
	return []Correlator{PodStateCorrelator{}, ReplicaFailureCorrelator{}}
}

func Analyze(g *graph.Graph, findings []models.Finding) []models.RootCause {
	return AnalyzeWith(g, findings, DefaultCorrelators())
}

// AnalyzeWith is a function that runs the given correlators and merges their output.
func AnalyzeWith(g *graph.Graph, findings []models.Finding, correlators []Correlator) []models.RootCause {
	merged := map[string]*models.RootCause{}

	var order []string

	for _, c := range correlators {
		for _, cause := range c.Correlate(g, findings) {
			cause.ID = string(cause.Kind) + ":" + cause.Resource.Key()

			existing, ok := merged[cause.ID]
			if !ok {
				copied := cause
				merged[cause.ID] = &copied
				order = append(order, cause.ID)

				continue
			}

			existing.FindingIDs = append(existing.FindingIDs, cause.FindingIDs...)
			existing.Evidence = append(existing.Evidence, cause.Evidence...)

			if existing.Reason == "" {
				existing.Reason = cause.Reason
			}

			// The same cause seen again keeps the strongest assessment, with its reason.
			if cause.Confidence.Rank() > existing.Confidence.Rank() {
				existing.Confidence = cause.Confidence
				existing.ConfidenceReason = cause.ConfidenceReason

				if cause.Reason != "" {
					existing.Reason = cause.Reason
				}
			}
		}
	}

	out := make([]models.RootCause, 0, len(order))

	for _, id := range order {
		c := *merged[id]
		c.FindingIDs = uniqueSorted(c.FindingIDs)
		c.Evidence = unique(c.Evidence)
		out = append(out, c)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]

		switch {
		case len(a.FindingIDs) != len(b.FindingIDs):
			return len(a.FindingIDs) > len(b.FindingIDs)
		case a.Confidence.Rank() != b.Confidence.Rank():
			return a.Confidence.Rank() > b.Confidence.Rank()
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		default:
			return a.Resource.Key() < b.Resource.Key()
		}
	})

	return out
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))

	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}

	return out
}

func uniqueSorted(in []string) []string {
	out := unique(in)
	sort.Strings(out)

	return out
}
