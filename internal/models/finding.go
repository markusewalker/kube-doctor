package models

import (
	"fmt"
	"strings"
)

const (
	CauseApplicationCrash      CauseKind = "ApplicationCrash"
	CauseContainerStartFailure CauseKind = "ContainerStartFailure"
	CauseImagePullFailure      CauseKind = "ImagePullFailure"
	CauseInsufficientResources CauseKind = "InsufficientResources"
	CauseNodeNotReady          CauseKind = "NodeNotReady"
	CauseOOMKilled             CauseKind = "OOMKilled"
	CauseReadinessFailure      CauseKind = "ReadinessFailure"
	CauseReplicaFailure        CauseKind = "ReplicaFailure"
	CauseSchedulingConstraint  CauseKind = "SchedulingConstraint"
	CauseStorageUnavailable    CauseKind = "StorageUnavailable"

	ConfidenceLow    Confidence = "low"
	ConfidenceMedium Confidence = "medium"
	ConfidenceHigh   Confidence = "high"

	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityInfo     Severity = "info"
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
)

type Severity string
type CauseKind string
type Confidence string

type Finding struct {
	Description string    `json:"description"`
	Evidence    []string  `json:"evidence"`
	ID          string    `json:"id"`
	Resource    ObjectRef `json:"resource"`
	RuleID      string    `json:"ruleId"`
	Severity    Severity  `json:"severity"`
	Title       string    `json:"title"`
}

type FindingSummary struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Info     int `json:"info"`
	Low      int `json:"low"`
	Medium   int `json:"medium"`
	Total    int `json:"total"`
}

type DiagnosticReport struct {
	ClusterName string         `json:"clusterName"`
	Findings    []Finding      `json:"findings"`
	Namespace   string         `json:"namespace,omitempty"`
	RootCauses  []RootCause    `json:"rootCauses"`
	Summary     FindingSummary `json:"summary"`
}

type RootCause struct {
	Confidence       Confidence    `json:"confidence"`
	ConfidenceReason string        `json:"confidenceReason"`
	Evidence         []string      `json:"evidence"`
	FindingIDs       []string      `json:"findingIds"`
	ID               string        `json:"id"`
	Kind             CauseKind     `json:"kind"`
	Reason           string        `json:"reason"`
	Remediations     []Remediation `json:"remediations"`
	Resource         ObjectRef     `json:"resource"`
	Summary          string        `json:"summary"`
}

func (c Confidence) Rank() int {
	switch c {
	case ConfidenceHigh:
		return 3
	case ConfidenceMedium:
		return 2
	case ConfidenceLow:
		return 1
	default:
		return 0
	}
}

func (s Severity) Rank() int {
	switch s {
	case SeverityCritical:
		return 5
	case SeverityHigh:
		return 4
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 2
	case SeverityInfo:
		return 1
	default:
		return 0
	}
}

func ParseSeverity(name string) (Severity, error) {
	severityLevel := Severity(strings.ToLower(strings.TrimSpace(name)))
	if severityLevel.Rank() == 0 {
		return "", fmt.Errorf("unknown severity %q (want critical, high, medium, low or info)", name)
	}

	return severityLevel, nil
}
