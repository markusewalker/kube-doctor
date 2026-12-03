package rootcause

import (
	"fmt"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type ReplicaFailureCorrelator struct{}

// Correlate is a function that correlates findings related to replica failures and returns the root causes.
func (ReplicaFailureCorrelator) Correlate(g *graph.Graph, findings []models.Finding) []models.RootCause {
	var out []models.RootCause

	for _, finding := range findings {
		if finding.Resource.Kind != kindDeployment {
			continue
		}

		for _, rs := range g.ReplicaSetsOf(finding.Resource) {
			for _, c := range rs.Conditions {
				if c.Type != "ReplicaFailure" || c.Status != "True" {
					continue
				}

				out = append(out, models.RootCause{
					Confidence:       models.ConfidenceHigh,
					ConfidenceReason: "the ReplicaSet controller itself reports ReplicaFailure",
					Evidence: []string{
						fmt.Sprintf("replicaset %s/%s reports ReplicaFailure (%s): %s", rs.Namespace, rs.Name, c.Reason, c.Message),
						fmt.Sprintf("replicaset has %d of %d desired replicas available", rs.AvailableReplicas, rs.DesiredReplicas),
					},
					FindingIDs: []string{finding.ID},
					Kind:       models.CauseReplicaFailure,
					Reason:     c.Reason + ": " + c.Message,
					Resource:   graph.ReplicaSetRef(rs.Namespace, rs.Name),
					Summary:    fmt.Sprintf("ReplicaSet %s/%s cannot create pods", rs.Namespace, rs.Name),
				})
			}
		}
	}

	return out
}
