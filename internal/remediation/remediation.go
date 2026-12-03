package remediation

import (
	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type Provider interface {
	Recommend(cause models.RootCause, g *graph.Graph) []models.Remediation
}

func DefaultProviders() []Provider {
	return []Provider{BuiltinProvider{}}
}

// Apply is a function that asks each provider for remediations and returns copies of the causes
// with them attached, in provider order.
func Apply(graph *graph.Graph, causes []models.RootCause, providers ...Provider) []models.RootCause {
	out := make([]models.RootCause, 0, len(causes))

	for _, cause := range causes {
		remediations := []models.Remediation{}

		for _, provider := range providers {
			for _, recommendation := range provider.Recommend(cause, graph) {
				if clean, ok := sanitize(recommendation); ok {
					remediations = append(remediations, clean)
				}
			}
		}

		cause.Remediations = remediations
		out = append(out, cause)
	}

	return out
}

// sanitize is a helper function that validates and cleans up a remediation.
// It returns the sanitized remediation and a boolean indicating if it is valid.
func sanitize(remediation models.Remediation) (models.Remediation, bool) {
	if remediation.Title == "" {
		return models.Remediation{}, false
	}

	var commands []models.Command

	for _, c := range remediation.Commands {
		if c.Validate() == nil {
			commands = append(commands, c)
		}
	}

	remediation.Commands = commands

	if remediation.Description == "" && len(remediation.Commands) == 0 {
		return models.Remediation{}, false
	}

	return remediation, true
}
