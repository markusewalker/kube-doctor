package rootcause

import (
	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	kindPod        = "Pod"
	kindDeployment = "Deployment"
)

type PodStateCorrelator struct{}

// Correlate is a function that correlates findings related to pod states and returns the root causes.
func (PodStateCorrelator) Correlate(g *graph.Graph, findings []models.Finding) []models.RootCause {
	byPod := map[string][]string{}

	for _, finding := range findings {
		if finding.Resource.Kind == kindPod {
			byPod[finding.Resource.Key()] = append(byPod[finding.Resource.Key()], finding.ID)
		}
	}

	var out []models.RootCause

	for _, finding := range findings {
		var pods []models.Pod

		switch finding.Resource.Kind {
		case kindPod:
			if pod, ok := g.Pod(finding.Resource); ok {
				pods = []models.Pod{pod}
			}
		case kindDeployment:
			pods = g.PodsOf(finding.Resource)
		default:
			continue
		}

		for _, pod := range pods {
			c, ok := classifyPod(g, pod)
			if !ok {
				continue
			}

			ids := append([]string{finding.ID}, byPod[graph.PodRef(pod.Namespace, pod.Name).Key()]...)

			out = append(out, models.RootCause{
				Confidence:       c.confidence,
				ConfidenceReason: c.confidenceReason,
				Evidence:         c.evidence,
				FindingIDs:       ids,
				Kind:             c.kind,
				Reason:           c.reason,
				Resource:         c.resource,
				Summary:          c.summary,
			})
		}
	}

	return out
}
