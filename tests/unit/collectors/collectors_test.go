package collectors_test

import (
	"context"
	"errors"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/collectors"
	"github.com/markusewalker/kubedoctor/internal/models"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func meta(ns, name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }

func TestCollectors(t *testing.T) {
	cs := fake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: meta("", "n1")},
		&corev1.Node{ObjectMeta: meta("", "n2")},
		&corev1.Pod{ObjectMeta: meta("a", "p1")},
		&corev1.Pod{ObjectMeta: meta("b", "p2")},
		&appsv1.Deployment{ObjectMeta: meta("a", "d1")},
	)
	ctx := context.Background()

	nodes, err := collectors.CollectNodes(ctx, cs)
	if err != nil || len(nodes) != 2 {
		t.Errorf("nodes: %d, %v", len(nodes), err)
	}

	pods, err := collectors.CollectPods(ctx, cs, "")
	if err != nil || len(pods) != 2 {
		t.Errorf("pods (all namespaces): %d, %v", len(pods), err)
	}

	deps, err := collectors.CollectDeployments(ctx, cs, "")
	if err != nil || len(deps) != 1 {
		t.Errorf("deployments: %d, %v", len(deps), err)
	}
}

func TestNormalizeNode(t *testing.T) {
	cs := fake.NewSimpleClientset(
		&corev1.Node{ObjectMeta: meta("", "ready"), Spec: corev1.NodeSpec{Unschedulable: true},
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{
				{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionTrue, Reason: "Low"},
				{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
			}}},
		&corev1.Node{ObjectMeta: meta("", "notready"),
			Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionUnknown}}}},
		&corev1.Node{ObjectMeta: meta("", "nocond")},
	)
	nodes, _ := collectors.CollectNodes(context.Background(), cs)
	by := map[string]models.Node{}
	for _, n := range nodes {
		by[n.Name] = n
	}

	if !by["ready"].Ready || !by["ready"].Unschedulable || len(by["ready"].Conditions) != 2 || by["ready"].Conditions[0].Reason != "Low" {
		t.Errorf("ready: %+v", by["ready"])
	}

	if by["notready"].Ready || by["nocond"].Ready {
		t.Error("nodes without Ready=True must not be ready")
	}
}

func TestNormalizePod(t *testing.T) {
	cs := fake.NewSimpleClientset(&corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "p",
			OwnerReferences: []metav1.OwnerReference{{Kind: "ReplicaSet", Name: "rs-1"}}},
		Spec: corev1.PodSpec{NodeName: "n1"},
		Status: corev1.PodStatus{
			Phase:      corev1.PodRunning,
			Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: "Unschedulable", Message: "0/3 nodes"}},
			ContainerStatuses: []corev1.ContainerStatus{
				{Name: "crash", RestartCount: 5,
					State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff", Message: "back-off"}},
					LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137}}},
				{Name: "done", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Completed"}}},
				{Name: "ok", Ready: true, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
			},
		},
	})
	pods, _ := collectors.CollectPods(context.Background(), cs, "")
	p := pods[0]

	if p.Name != "p" || p.Namespace != "ns" || p.NodeName != "n1" || p.Phase != "Running" {
		t.Errorf("basics: %+v", p)
	}

	if len(p.Owners) != 1 || p.Owners[0] != (models.ObjectRef{Kind: "ReplicaSet", Name: "rs-1", Namespace: "ns"}) {
		t.Errorf("owners: %+v", p.Owners)
	}

	if len(p.Conditions) != 1 || p.Conditions[0].Reason != "Unschedulable" || p.Conditions[0].Message != "0/3 nodes" {
		t.Errorf("conditions: %+v", p.Conditions)
	}

	c := p.Containers
	if c[0].State != models.ContainerStateWaiting || c[0].Reason != "CrashLoopBackOff" || c[0].Message != "back-off" ||
		c[0].LastTerminatedReason != "OOMKilled" || c[0].LastTerminatedExitCode != 137 || c[0].RestartCount != 5 {
		t.Errorf("crash container: %+v", c[0])
	}

	if c[1].State != models.ContainerStateTerminated || c[1].Reason != "Completed" {
		t.Errorf("done container: %+v", c[1])
	}

	if c[2].State != models.ContainerStateRunning || !c[2].Ready {
		t.Errorf("ok container: %+v", c[2])
	}

	if p.Restarts() != 5 {
		t.Errorf("Restarts() = %d", p.Restarts())
	}
}

func TestNormalizeDeployment(t *testing.T) {
	three := int32(3)
	cs := fake.NewSimpleClientset(
		&appsv1.Deployment{ObjectMeta: meta("ns", "set"), Spec: appsv1.DeploymentSpec{Replicas: &three},
			Status: appsv1.DeploymentStatus{AvailableReplicas: 1, ReadyReplicas: 2, UpdatedReplicas: 3,
				Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentProgressing, Status: corev1.ConditionFalse, Reason: "ProgressDeadlineExceeded"}}}},
		&appsv1.Deployment{ObjectMeta: meta("ns", "unset")},
	)

	deps, _ := collectors.CollectDeployments(context.Background(), cs, "")
	by := map[string]models.Deployment{}
	for _, d := range deps {
		by[d.Name] = d
	}

	s := by["set"]
	if s.DesiredReplicas != 3 || s.AvailableReplicas != 1 || s.ReadyReplicas != 2 || s.UpdatedReplicas != 3 ||
		len(s.Conditions) != 1 || s.Conditions[0].Reason != "ProgressDeadlineExceeded" {
		t.Errorf("set: %+v", s)
	}

	if by["unset"].DesiredReplicas != 1 {
		t.Errorf("nil replicas should default to 1, got %d", by["unset"].DesiredReplicas)
	}
}

func TestCollectors_NamespaceFilter(t *testing.T) {
	cs := fake.NewSimpleClientset(
		&corev1.Pod{ObjectMeta: meta("a", "p1")},
		&corev1.Pod{ObjectMeta: meta("b", "p2")},
		&appsv1.Deployment{ObjectMeta: meta("a", "d1")},
		&appsv1.Deployment{ObjectMeta: meta("b", "d2")},
	)
	ctx := context.Background()

	pods, _ := collectors.CollectPods(ctx, cs, "b")
	if len(pods) != 1 || pods[0].Name != "p2" {
		t.Errorf("pods: %+v", pods)
	}

	deps, _ := collectors.CollectDeployments(ctx, cs, "a")
	if len(deps) != 1 || deps[0].Name != "d1" {
		t.Errorf("deployments: %+v", deps)
	}
}

func TestCollectReplicaSets(t *testing.T) {
	two := int32(2)
	cs := fake.NewSimpleClientset(
		&appsv1.ReplicaSet{
			ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "rs1",
				OwnerReferences: []metav1.OwnerReference{{Kind: "Deployment", Name: "web"}}},
			Spec: appsv1.ReplicaSetSpec{Replicas: &two},
			Status: appsv1.ReplicaSetStatus{AvailableReplicas: 1, ReadyReplicas: 1,
				Conditions: []appsv1.ReplicaSetCondition{{Type: appsv1.ReplicaSetReplicaFailure, Status: corev1.ConditionTrue, Reason: "FailedCreate", Message: "quota exceeded"}}},
		},
		&appsv1.ReplicaSet{ObjectMeta: meta("b", "rs2")},
	)
	ctx := context.Background()

	all, err := collectors.CollectReplicaSets(ctx, cs, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("all: %d, %v", len(all), err)
	}

	only, _ := collectors.CollectReplicaSets(ctx, cs, "a")
	if len(only) != 1 {
		t.Fatalf("namespace filter: %+v", only)
	}
	r := only[0]
	if r.DesiredReplicas != 2 || r.AvailableReplicas != 1 || r.ReadyReplicas != 1 ||
		len(r.Owners) != 1 || r.Owners[0] != (models.ObjectRef{Kind: "Deployment", Name: "web", Namespace: "a"}) ||
		len(r.Conditions) != 1 || r.Conditions[0].Message != "quota exceeded" {
		t.Errorf("normalized: %+v", r)
	}

	other, _ := collectors.CollectReplicaSets(ctx, cs, "b")
	if other[0].DesiredReplicas != 1 {
		t.Errorf("nil replicas should default to 1, got %d", other[0].DesiredReplicas)
	}
}

func TestCollectReplicaSets_Error(t *testing.T) {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "replicasets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})
	if _, err := collectors.CollectReplicaSets(context.Background(), cs, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestCollectors_Empty(t *testing.T) {
	cs := fake.NewSimpleClientset()
	if n, err := collectors.CollectNodes(context.Background(), cs); err != nil || len(n) != 0 {
		t.Errorf("got %d, %v", len(n), err)
	}
}

func TestCollectors_Errors(t *testing.T) {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})
	ctx := context.Background()

	if _, err := collectors.CollectNodes(ctx, cs); err == nil {
		t.Error("nodes: expected error")
	}

	if _, err := collectors.CollectPods(ctx, cs, ""); err == nil {
		t.Error("pods: expected error")
	}

	if _, err := collectors.CollectDeployments(ctx, cs, ""); err == nil {
		t.Error("deployments: expected error")
	}
}
