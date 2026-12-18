package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/service"
	"github.com/markusewalker/kubedoctor/internal/topology"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

//go:fix inline

func meta(ns, name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }

func int32Ptr(v int32) *int32 { return &v }

func owned(ns, name, kind, owner string) metav1.ObjectMeta {
	m := meta(ns, name)
	m.OwnerReferences = []metav1.OwnerReference{{Kind: kind, Name: owner}}
	return m
}

func cluster() *fake.Clientset {
	return fake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: meta("", "n1"), Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}},

		&appsv1.Deployment{ObjectMeta: meta("shop", "db"), Spec: appsv1.DeploymentSpec{Replicas: int32Ptr(2)}},
		&appsv1.ReplicaSet{ObjectMeta: owned("shop", "db-rs", "Deployment", "db")},
		&corev1.Pod{ObjectMeta: owned("shop", "db-1", "ReplicaSet", "db-rs"), Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			ContainerStatuses: []corev1.ContainerStatus{{Name: "db",
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff", Message: `Back-off pulling image "x:1": pull access denied`}}}},
		}},

		&appsv1.Deployment{ObjectMeta: meta("shop", "cache"), Spec: appsv1.DeploymentSpec{Replicas: int32Ptr(3)}, Status: appsv1.DeploymentStatus{AvailableReplicas: 2}},

		&corev1.Pod{ObjectMeta: meta("other", "api"), Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
			ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 6,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}},
		}},
	)
}

func severities(fs []models.Finding) map[string]models.Severity {
	out := map[string]models.Severity{}
	for _, f := range fs {
		out[f.Resource.Name] = f.Severity
	}
	return out
}

func TestDiagnose_AllNamespaces(t *testing.T) {
	res, err := service.Diagnose(context.Background(), cluster(), "my-cluster", service.DiagnoseOptions{})
	if err != nil {
		t.Fatal(err)
	}

	got := severities(res.Report.Findings)
	want := map[string]models.Severity{"db": models.SeverityCritical, "cache": models.SeverityMedium, "api": models.SeverityCritical}
	if len(got) != 3 || got["db"] != want["db"] || got["cache"] != want["cache"] || got["api"] != want["api"] {
		t.Fatalf("findings: %v", got)
	}

	if res.Report.ClusterName != "my-cluster" || res.Report.Namespace != "" || res.Report.Summary.Total != 3 {

		t.Errorf("report: %+v", res.Report)
	}
	if len(res.Findings) != 3 {
		t.Errorf("unfiltered findings: %d", len(res.Findings))
	}

	kinds := map[models.CauseKind]models.RootCause{}
	for _, c := range res.Report.RootCauses {
		kinds[c.Kind] = c
	}

	pull, ok := kinds[models.CauseImagePullFailure]
	if !ok || len(pull.Remediations) == 0 || pull.Reason == "" || pull.Resource.Name != "db-1" {
		t.Errorf("image pull cause missing or incomplete: %+v", pull)
	}

	if _, ok := kinds[models.CauseApplicationCrash]; !ok {
		t.Errorf("crash cause missing: %+v", res.Report.RootCauses)
	}
}

func TestDiagnose_NamespaceFilter(t *testing.T) {
	res, err := service.Diagnose(context.Background(), cluster(), "c", service.DiagnoseOptions{Namespace: "shop"})
	if err != nil {
		t.Fatal(err)
	}

	got := severities(res.Report.Findings)
	if len(got) != 2 || got["api"] != "" || res.Report.Namespace != "shop" {
		t.Errorf("shop should have db and cache only: %v", got)
	}

	for _, c := range res.Report.RootCauses {
		if c.Resource.Namespace != "shop" {
			t.Errorf("cause outside the namespace: %+v", c)
		}
	}
}

func TestDiagnose_MinSeverityFiltersReportNotFindings(t *testing.T) {
	res, err := service.Diagnose(context.Background(), cluster(), "c", service.DiagnoseOptions{MinSeverity: models.SeverityHigh})
	if err != nil {
		t.Fatal(err)
	}

	if got := severities(res.Report.Findings); len(got) != 2 || got["cache"] != "" {
		t.Errorf("report should hide the medium finding: %v", got)
	}

	if len(res.Findings) != 3 {
		t.Errorf("Findings must stay unfiltered, got %d", len(res.Findings))
	}

	if res.Report.Summary.Total != 2 {
		t.Errorf("summary should describe the shown findings: %+v", res.Report.Summary)
	}
}

func TestDiagnose_EmptyClusterHasNonNilSlices(t *testing.T) {
	res, err := service.Diagnose(context.Background(), fake.NewSimpleClientset(), "c", service.DiagnoseOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if res.Report.Findings == nil || res.Report.RootCauses == nil || res.Report.Summary.Total != 0 {
		t.Errorf("got %+v", res.Report)
	}
}

func failing(resource string) *fake.Clientset {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})

	return cs
}

func TestDiagnose_PropagatesCollectionErrors(t *testing.T) {
	for _, resource := range []string{"nodes", "pods", "deployments", "replicasets", "events"} {
		if _, err := service.Diagnose(context.Background(), failing(resource), "c", service.DiagnoseOptions{}); err == nil {
			t.Errorf("%s: expected an error", resource)
		}
	}
}

func TestHealth(t *testing.T) {
	report, err := service.Health(context.Background(), cluster(), "c")
	if err != nil {
		t.Fatal(err)
	}

	if report.ClusterName != "c" || report.TotalNodes != 1 || report.ReadyNodes != 1 || report.TotalPods != 2 ||
		report.PendingPods != 1 || report.CrashLoopingPods != 1 || report.TotalDeployments != 2 || report.HealthyDeployments != 0 ||
		report.Status != "Degraded" {
		t.Errorf("report: %+v", report)
	}
}

func TestHealth_PropagatesErrors(t *testing.T) {
	for _, resource := range []string{"nodes", "pods", "deployments"} {
		if _, err := service.Health(context.Background(), failing(resource), "c"); err == nil {
			t.Errorf("%s: expected an error", resource)
		}
	}
}

func TestTopology(t *testing.T) {
	tp, err := service.Topology(context.Background(), cluster(), "my-cluster", service.TopologyOptions{View: topology.ViewAll})
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]topology.Node{}
	for _, n := range tp.Nodes {
		ids[n.ID] = n
	}

	if tp.ClusterName != "my-cluster" || tp.View != topology.ViewAll {
		t.Errorf("metadata: %+v", tp)
	}

	// The image-pull pod hangs off its replica set and deployment, and carries the finding about it.
	for _, id := range []string{"Deployment/shop/db", "ReplicaSet/shop/db-rs", "Pod/shop/db-1", "Pod/other/api", "Node/n1"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing %s", id)
		}
	}
	if db := ids["Deployment/shop/db"]; db.Status != topology.StatusCritical || len(db.Findings) == 0 {
		t.Errorf("deployment: %+v", db)
	}
}

func TestTopology_NamespaceAndDefaultView(t *testing.T) {
	tp, err := service.Topology(context.Background(), cluster(), "c", service.TopologyOptions{Namespace: "shop"})
	if err != nil {
		t.Fatal(err)
	}

	if tp.View != topology.ViewFindings || tp.Namespace != "shop" {
		t.Errorf("metadata: %+v", tp)
	}
	for _, n := range tp.Nodes {
		if n.Namespace != "" && n.Namespace != "shop" {
			t.Errorf("%s is outside the namespace", n.ID)
		}
	}
}

func TestTopology_PropagatesCollectionErrors(t *testing.T) {
	for _, resource := range []string{"nodes", "pods", "deployments", "replicasets", "events"} {
		if _, err := service.Topology(context.Background(), failing(resource), "c", service.TopologyOptions{}); err == nil {
			t.Errorf("%s: expected an error", resource)
		}
	}
}
