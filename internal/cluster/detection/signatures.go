package detection

import (
	"slices"
)

func contains(values []string, target string) bool {
	return slices.Contains(values, target)
}

func containsNamespace(values []string, target string) bool {
	return contains(values, target)
}
