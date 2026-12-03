package detection

type Registry struct {
	detectors []Detector
}

// Detect is a function that iterates over all registered detectors, collects their results and
// return the aggregated results from all detectors.
func (r *Registry) Detect(snapshot Snapshot) []Result {
	var results []Result

	for _, detector := range r.detectors {
		detected := detector.Detect(snapshot)
		results = append(results, detected...)
	}

	return results
}

// NewDefaultRegistry is a function that creates a new registry with the default set of detectors registered.
func NewDefaultRegistry() *Registry {
	registry := NewRegistry()

	registry.Register(&DistributionDetector{})
	registry.Register(&ProviderDetector{})

	return registry
}

func NewRegistry() *Registry {
	return &Registry{detectors: []Detector{}}
}

func (r *Registry) Register(detector Detector) {
	if detector == nil {
		return
	}

	r.detectors = append(r.detectors, detector)
}
