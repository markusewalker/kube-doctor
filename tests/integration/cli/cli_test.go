package cli_test

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cli"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	oldArgs, oldOut := os.Args, os.Stdout
	r, w, _ := os.Pipe()
	full := append([]string{"kubedoctor", "--context", ""}, args...)

	if len(args) > 0 && (args[0] == "health" || args[0] == "diagnose" || (len(args) > 1 && args[0] == "cluster" && args[1] == "info")) &&
		!slices.Contains(args, "-a") && !slices.Contains(args, "--all") {
		full = append(full, "--all=false")
	}

	os.Args = full
	os.Stdout = w
	defer func() { os.Args, os.Stdout = oldArgs, oldOut }()

	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()

	err := cli.Execute()
	_ = w.Close()
	return <-done, err
}

func list(apiVersion, kind string, items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{"kind": kind, "apiVersion": apiVersion, "items": items}
}

func node(name, ready string) map[string]any {
	return map[string]any{
		"metadata": map[string]any{"name": name, "labels": map[string]string{"node-role.kubernetes.io/control-plane": ""}},
		"status": map[string]any{
			"conditions": []map[string]string{{"type": "Ready", "status": ready}},
			"nodeInfo":   map[string]string{"osImage": "Ubuntu", "containerRuntimeVersion": "containerd://1.7"},
		},
	}
}

func pod(name, phase string, restarts int) map[string]any {
	return map[string]any{
		"metadata": map[string]string{"name": name, "namespace": "default"},
		"status": map[string]any{
			"phase":             phase,
			"containerStatuses": []map[string]any{{"name": "c", "restartCount": restarts}},
		},
	}
}

func crashLoopPod(name string) map[string]any {
	p := pod(name, "Running", 5)
	p["status"].(map[string]any)["containerStatuses"] = []map[string]any{{
		"name": "c", "restartCount": 5,
		"state": map[string]any{"waiting": map[string]string{"reason": "CrashLoopBackOff"}},
	}}

	return p
}

func deployment(name string, desired, available int) map[string]any {
	return map[string]any{
		"metadata": map[string]string{"name": name, "namespace": "default"},
		"spec":     map[string]any{"replicas": desired},
		"status":   map[string]any{"availableReplicas": available},
	}
}

func cluster(t *testing.T, nodes, pods, deps []map[string]any) string {
	t.Helper()
	srv := testutil.RouteServer(t, map[string]any{
		"/version":                  map[string]string{"gitVersion": "v1.36.5+rke2r1", "platform": "linux/amd64"},
		"/api":                      map[string]any{"kind": "APIVersions", "versions": []string{"v1"}},
		"/apis":                     map[string]any{"kind": "APIGroupList", "groups": []any{}},
		"/api/v1/namespaces":        list("v1", "NamespaceList"),
		"/api/v1/nodes":             list("v1", "NodeList", nodes...),
		"/api/v1/pods":              list("v1", "PodList", pods...),
		"/apis/apps/v1/deployments": list("apps/v1", "DeploymentList", deps...),
	})
	return testutil.WriteKubeconfig(t, srv.URL, "test-ctx")
}

func TestHealth_JSON_Healthy(t *testing.T) {
	cluster := cluster(t,
		[]map[string]any{node("n1", "True")},
		[]map[string]any{pod("p1", "Running", 0)},
		[]map[string]any{deployment("d1", 2, 2)})

	out, err := run(t, "health", "--kubeconfig", cluster, "--output", "json")
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}

	want := map[string]any{
		"clusterName": "test-ctx", "status": "Healthy",
		"totalNodes": 1.0, "readyNodes": 1.0,
		"totalPods": 1.0, "runningPods": 1.0, "pendingPods": 0.0, "failedPods": 0.0, "restartingPods": 0.0,
		"totalDeployments": 1.0, "healthyDeployments": 1.0,
	}

	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestHealth_JSON_Degraded(t *testing.T) {
	tests := []struct {
		name  string
		nodes []map[string]any
		pods  []map[string]any
		deps  []map[string]any
	}{
		{"node not ready", []map[string]any{node("n", "False")}, nil, nil},
		{"pending pod", []map[string]any{node("n", "True")}, []map[string]any{pod("p", "Pending", 0)}, nil},
		{"failed pod", []map[string]any{node("n", "True")}, []map[string]any{pod("p", "Failed", 0)}, nil},
		{"crash looping pod", []map[string]any{node("n", "True")}, []map[string]any{crashLoopPod("p")}, nil},
		{"unavailable deployment", []map[string]any{node("n", "True")}, nil, []map[string]any{deployment("d", 3, 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cluster := cluster(t, tt.nodes, tt.pods, tt.deps)
			out, err := run(t, "health", "--kubeconfig", cluster, "--output", "json")
			if err != nil {
				t.Fatal(err)
			}

			var got struct{ Status string }
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}

			if got.Status != "Degraded" {
				t.Errorf("status = %q, want Degraded", got.Status)
			}
		})
	}
}

func TestHealth_Table(t *testing.T) {
	cluster := cluster(t,
		[]map[string]any{node("n1", "True"), node("n2", "False")},
		[]map[string]any{pod("p1", "Running", 0), pod("p2", "Pending", 0)},
		[]map[string]any{deployment("d1", 1, 1)})

	out, err := run(t, "health", "--kubeconfig", cluster, "--output", "table")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"Health Assessment", "test-ctx", "Degraded",
		"1/2 ready", "1/1 available", "2 total",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestHealth_InvalidFormat(t *testing.T) {
	cluster := cluster(t, nil, nil, nil)
	_, err := run(t, "health", "--kubeconfig", cluster, "--output", "yaml")
	if err == nil || !strings.Contains(err.Error(), "unsupported output format") {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestHealth_BadKubeconfig(t *testing.T) {
	if _, err := run(t, "health", "--kubeconfig", "/nonexistent/kubeconfig", "--output", "table"); err == nil {
		t.Fatal("expected error")
	}
}

func TestClusterInfo(t *testing.T) {
	cluster := cluster(t,
		[]map[string]any{node("cp-1", "True")}, nil, nil)

	out, err := run(t, "cluster", "info", "--kubeconfig", cluster)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"Cluster Information", "test-ctx", "test-cluster",
		"v1.36.5+rke2r1", "linux/amd64", "RKE2",
		"cp-1", "Ready", "containerd", "control-plane",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}

	if strings.Contains(out, "containerd://") {
		t.Error("runtime scheme should be stripped")
	}
}

func TestClusterInfo_UnreachableAPI(t *testing.T) {
	cluster := testutil.WriteKubeconfig(t, "http://127.0.0.1:1", "ctx")
	_, err := run(t, "cluster", "info", "--kubeconfig", cluster)
	if err == nil || !strings.Contains(err.Error(), "cluster discovery failed") {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestUnknownCommand(t *testing.T) {
	if _, err := run(t, "bogus"); err == nil {
		t.Fatal("expected error")
	}
}

func TestHealth_RestartsAloneStayHealthy(t *testing.T) {
	cluster := cluster(t, []map[string]any{node("n", "True")}, []map[string]any{pod("p", "Running", 3)}, nil)
	out, err := run(t, "health", "--kubeconfig", cluster, "--output", "json")
	if err != nil {
		t.Fatal(err)
	}

	var got struct {
		Status         string
		RestartingPods int
	}

	_ = json.Unmarshal([]byte(out), &got)
	if got.Status != "Healthy" || got.RestartingPods != 1 {
		t.Errorf("got %+v", got)
	}
}
