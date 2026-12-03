package models

import "time"

const (
	ContainerStateRunning    = "Running"
	ContainerStateTerminated = "Terminated"
	ContainerStateWaiting    = "Waiting"

	EventTypeNormal  = "Normal"
	EventTypeWarning = "Warning"

	ReasonCrashLoopBackOff = "CrashLoopBackOff"
)

type Condition struct {
	Message string `json:"message,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Status  string `json:"status"`
	Type    string `json:"type"`
}

type ObjectRef struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

type Node struct {
	Conditions    []Condition `json:"conditions"`
	Name          string      `json:"name"`
	Ready         bool        `json:"ready"`
	Unschedulable bool        `json:"unschedulable"`
}

type ContainerStatus struct {
	LastTerminatedExitCode int32  `json:"lastTerminatedExitCode,omitempty"`
	LastTerminatedReason   string `json:"lastTerminatedReason,omitempty"`
	Message                string `json:"message,omitempty"`
	Name                   string `json:"name"`
	Ready                  bool   `json:"ready"`
	Reason                 string `json:"reason,omitempty"`
	RestartCount           int32  `json:"restartCount"`
	State                  string `json:"state"`
}

type Pod struct {
	Conditions   []Condition       `json:"conditions"`
	Containers   []ContainerStatus `json:"containers"`
	CreationTime time.Time         `json:"creationTime"`
	Name         string            `json:"name"`
	Namespace    string            `json:"namespace"`
	NodeName     string            `json:"nodeName,omitempty"`
	Owners       []ObjectRef       `json:"owners,omitempty"`
	Phase        string            `json:"phase"`
}

type Deployment struct {
	AvailableReplicas int32       `json:"availableReplicas"`
	Conditions        []Condition `json:"conditions"`
	DesiredReplicas   int32       `json:"desiredReplicas"`
	Name              string      `json:"name"`
	Namespace         string      `json:"namespace"`
	ReadyReplicas     int32       `json:"readyReplicas"`
	UpdatedReplicas   int32       `json:"updatedReplicas"`
}

type Event struct {
	Count     int32     `json:"count"`
	LastSeen  time.Time `json:"lastSeen"`
	Message   string    `json:"message"`
	Namespace string    `json:"namespace"`
	Object    ObjectRef `json:"object"`
	Reason    string    `json:"reason"`
	Type      string    `json:"type"`
}

type ReplicaSet struct {
	AvailableReplicas int32       `json:"availableReplicas"`
	Conditions        []Condition `json:"conditions"`
	DesiredReplicas   int32       `json:"desiredReplicas"`
	Name              string      `json:"name"`
	Namespace         string      `json:"namespace"`
	Owners            []ObjectRef `json:"owners,omitempty"`
	ReadyReplicas     int32       `json:"readyReplicas"`
}

func (p Pod) Restarts() int32 {
	var total int32
	for _, c := range p.Containers {
		total += c.RestartCount
	}

	return total
}

func (c ContainerStatus) IsCrashLooping() bool {
	return c.State == ContainerStateWaiting && c.Reason == ReasonCrashLoopBackOff
}

func (p Pod) IsCrashLooping() bool {
	for _, c := range p.Containers {
		if c.IsCrashLooping() {
			return true
		}
	}

	return false
}

func (r ObjectRef) Key() string {
	if r.Namespace == "" {
		return r.Kind + "/" + r.Name
	}

	return r.Kind + "/" + r.Namespace + "/" + r.Name
}
