package service

import (
	"context"

	"github.com/markusewalker/kubedoctor/internal/collectors"
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/diagnostics/rules"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/remediation"
	"github.com/markusewalker/kubedoctor/internal/rootcause"
	"github.com/markusewalker/kubedoctor/internal/topology"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type DiagnoseOptions struct {
	MinSeverity models.Severity
	Namespace   string
}

type DiagnoseResult struct {
	Findings []models.Finding
	Report   models.DiagnosticReport
}

type TopologyOptions struct {
	Namespace string
	View      string
}

// Snapshot is a function that collects the cluster state the diagnostic rules evaluate.
func Snapshot(ctx context.Context, cs kubernetes.Interface, namespace string) (diagnostics.Snapshot, error) {
	var snapshot diagnostics.Snapshot
	var err error

	snapshot.Nodes, err = collectors.CollectNodes(ctx, cs)
	if err != nil {
		return snapshot, err
	}

	snapshot.Pods, err = collectors.CollectPods(ctx, cs, namespace)
	if err != nil {
		return snapshot, err
	}

	snapshot.Deployments, err = collectors.CollectDeployments(ctx, cs, namespace)
	if err != nil {
		return snapshot, err
	}

	snapshot.ReplicaSets, err = collectors.CollectReplicaSets(ctx, cs, namespace)
	if err != nil {
		return snapshot, err
	}

	snapshot.Events, err = collectors.CollectEvents(ctx, cs, collectors.EventOptions{Namespace: namespace})
	if err != nil {
		return snapshot, err
	}

	return snapshot, nil
}

// Diagnose is a function that collects the cluster state, runs the diagnostic rules, explains the
// findings with root causes, and attaches recommended next steps.
func Diagnose(ctx context.Context, cs kubernetes.Interface, clusterName string, opts DiagnoseOptions) (DiagnoseResult, error) {
	snapshot, err := Snapshot(ctx, cs, opts.Namespace)
	if err != nil {
		return DiagnoseResult{}, err
	}

	all := rules.NewDefaultRegistry().Run(snapshot)
	resourceGraph := snapshot.Graph()
	causes := remediation.Apply(resourceGraph, rootcause.Analyze(resourceGraph, all), remediation.DefaultProviders()...)
	shown := diagnostics.FilterBySeverity(all, opts.MinSeverity)

	return DiagnoseResult{
		Findings: all,
		Report:   diagnostics.NewReport(clusterName, opts.Namespace, shown, diagnostics.RestrictRootCauses(causes, shown)),
	}, nil
}

// Health is a function that collects nodes, pods and deployments across all namespaces and assesses
// the cluster's overall health.
func Health(ctx context.Context, cs kubernetes.Interface, clusterName string) (models.HealthReport, error) {
	nodes, err := collectors.CollectNodes(ctx, cs)
	if err != nil {
		return models.HealthReport{}, err
	}

	pods, err := collectors.CollectPods(ctx, cs, metav1.NamespaceAll)
	if err != nil {
		return models.HealthReport{}, err
	}

	deployments, err := collectors.CollectDeployments(ctx, cs, metav1.NamespaceAll)
	if err != nil {
		return models.HealthReport{}, err
	}

	return diagnostics.AssessHealth(clusterName, nodes, pods, deployments), nil
}

// Topology is a function that collects the cluster state, finds what is wrong, and builds the graph of
// how resources relate, each with its health and the findings about it.
func Topology(ctx context.Context, cs kubernetes.Interface, clusterName string, opts TopologyOptions) (topology.Topology, error) {
	snapshot, err := Snapshot(ctx, cs, opts.Namespace)
	if err != nil {
		return topology.Topology{}, err
	}

	findings := rules.NewDefaultRegistry().Run(snapshot)

	return topology.Build(snapshot, findings, topology.Options{
		ClusterName: clusterName,
		Namespace:   opts.Namespace,
		View:        opts.View,
	}), nil
}
