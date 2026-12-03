package models

type ClusterInfo struct {
	APIEndpoint   string         `json:"apiEndpoint"`
	Context       string         `json:"context"`
	Cluster       string         `json:"cluster"`
	Distribution  Identification `json:"distribution"`
	Nodes         []NodeMetadata `json:"nodes"`
	NotReadyNodes int            `json:"notReadyNodes"`
	Platform      string         `json:"platform"`
	Provider      Identification `json:"provider"`
	ReadyNodes    int            `json:"readyNodes"`
	TotalNodes    int            `json:"totalNodes"`
	Version       string         `json:"version"`
}

type Identification struct {
	Confidence string   `json:"confidence"`
	Evidence   []string `json:"evidence"`
	Name       string   `json:"name"`
}

type NodeMetadata struct {
	ContainerRuntime string `json:"containerRuntime"`
	Name             string `json:"name"`
	OSImage          string `json:"osImage"`
	Roles            string `json:"roles"`
	Status           string `json:"status"`
}
