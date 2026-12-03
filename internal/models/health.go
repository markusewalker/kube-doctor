package models

type HealthReport struct {
	ClusterName        string `json:"clusterName"`
	CrashLoopingPods   int    `json:"crashLoopingPods"`
	FailedPods         int    `json:"failedPods"`
	HealthyDeployments int    `json:"healthyDeployments"`
	ReadyNodes         int    `json:"readyNodes"`
	RestartingPods     int    `json:"restartingPods"`
	RunningPods        int    `json:"runningPods"`
	PendingPods        int    `json:"pendingPods"`
	Status             string `json:"status"`
	TotalDeployments   int    `json:"totalDeployments"`
	TotalNodes         int    `json:"totalNodes"`
	TotalPods          int    `json:"totalPods"`
}
