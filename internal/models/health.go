package models

type HealthReport struct {
	ClusterName            string                  `json:"clusterName"`
	CrashLoopingPods       int                     `json:"crashLoopingPods"`
	FailedPods             int                     `json:"failedPods"`
	HealthyDeployments     int                     `json:"healthyDeployments"`
	ReadyNodes             int                     `json:"readyNodes"`
	RestartingPods         int                     `json:"restartingPods"`
	RunningPods            int                     `json:"runningPods"`
	PendingPods            int                     `json:"pendingPods"`
	Status                 string                  `json:"status"`
	TotalDeployments       int                     `json:"totalDeployments"`
	TotalNodes             int                     `json:"totalNodes"`
	TotalPods              int                     `json:"totalPods"`
	UnavailableDeployments []UnavailableDeployment `json:"unavailableDeployments"`
}

type UnavailableDeployment struct {
	AvailableReplicas int32  `json:"availableReplicas"`
	DesiredReplicas   int32  `json:"desiredReplicas"`
	Name              string `json:"name"`
	Namespace         string `json:"namespace"`
}
