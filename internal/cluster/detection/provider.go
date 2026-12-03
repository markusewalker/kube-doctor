package detection

import (
	"sort"
	"strings"
)

type ProviderDetector struct{}

// Detect is a function that analyzes the provided cluster snapshot and attempts to identify the infrastructure provider.
func (d *ProviderDetector) Detect(snapshot Snapshot) []Result {
	return d.ProviderDetect(snapshot)
}

func (d *ProviderDetector) Name() string {
	return "provider"
}

// ProviderDetect is a function that analyzes the provided cluster snapshot and attempts to identify the infrastructure provider.
func (d *ProviderDetector) ProviderDetect(snapshot Snapshot) []Result {
	providers := map[string][]string{
		"AWS": {
			"eks.amazonaws.com/",
			"node.k8s.amazonaws.com/instance-type",
		},
		"Azure": {
			"kubernetes.azure.com/",
			"agentpool",
		},
		"DigitalOcean": {
			"doks.digitalocean.com/",
		},
		"Google Cloud": {
			"cloud.google.com/gke-",
			"cloud.google.com/gke-nodepool",
		},
		"Oracle Cloud": {
			"oke.oraclecloud.com/",
		},
	}

	idPrefixes := map[string]string{
		"aws://":   "AWS",
		"azure://": "Azure",
		"gce://":   "Google Cloud",
		"oci://":   "Oracle Cloud",
	}

	type match struct {
		evidence []string
		byID     bool
	}

	matches := make(map[string]*match)

	// Record a match for the given provider with the provided evidence and whether it was identified by ID.
	add := func(provider, evidence string, byID bool) {
		foundMatch, ok := matches[provider]
		if !ok {
			foundMatch = &match{}
			matches[provider] = foundMatch
		}

		foundMatch.evidence = append(foundMatch.evidence, evidence)
		foundMatch.byID = foundMatch.byID || byID
	}

	for _, node := range snapshot.Nodes {
		providerID := strings.ToLower(node.ProviderID)

		for prefix, provider := range idPrefixes {
			if strings.HasPrefix(providerID, prefix) {
				add(provider, "Node provider ID identifies "+provider+" infrastructure", true)
			}
		}

		for provider, prefixes := range providers {
			for label := range node.Labels {
				for _, prefix := range prefixes {
					if strings.HasPrefix(strings.ToLower(label), strings.ToLower(prefix)) {
						add(provider, provider+" node label detected: "+label, false)
					}
				}
			}
		}
	}

	var bestMatch string

	for provider, match := range matches {
		if bestMatch == "" || (match.byID && !matches[bestMatch].byID) || (match.byID == matches[bestMatch].byID && provider < bestMatch) {
			bestMatch = provider
		}
	}

	// If a best match is found, then return it with the appropriate level of confidence and evidence.
	if bestMatch != "" {
		confidence := ConfidenceMedium

		if matches[bestMatch].byID {
			confidence = ConfidenceHigh
		}

		sort.Strings(matches[bestMatch].evidence)

		return []Result{{
			Category:   CategoryProvider,
			Confidence: confidence,
			Evidence:   matches[bestMatch].evidence,
			Name:       bestMatch,
		}}
	}

	return []Result{{
		Category:   CategoryProvider,
		Confidence: ConfidenceLow,
		Evidence:   []string{"No recognized infrastructure provider signature detected"},
		Name:       "Self-managed / Unknown",
	}}
}
