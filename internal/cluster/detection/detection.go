package detection

const (
	ConfidenceLow    Confidence = "low"
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"

	CategoryDistribution Category = "distribution"
	CategoryProvider     Category = "provider"
)

type Category string
type Confidence string

type NodeMetadata struct {
	Architecture     string
	ContainerRuntime string
	KernelVersion    string
	KubeletVersion   string
	Labels           map[string]string
	Name             string
	ProviderID       string
	OperatingSystem  string
	OSImage          string
}

type Result struct {
	Category   Category
	Confidence Confidence
	Evidence   []string
	Name       string
}

type Snapshot struct {
	APIGroups         []string
	KubernetesVersion string
	Namespaces        []string
	Nodes             []NodeMetadata
}

type Detector interface {
	Name() string
	Detect(snapshot Snapshot) []Result
}
