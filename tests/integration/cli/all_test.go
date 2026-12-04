package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cli"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

// diagServer is a fake cluster used for the diagnose command. Simulates a crashing pod.
func diagServer(t *testing.T, crashing bool) string {
	t.Helper()

	pods := []map[string]any{}
	if crashing {
		pods = append(pods, crashLoopPod("api"))
	}

	return testutil.RouteServer(t, map[string]any{
		"/api/v1/nodes":             list("v1", "NodeList", node("n1", "True")),
		"/api/v1/pods":              list("v1", "PodList", pods...),
		"/apis/apps/v1/deployments": list("apps/v1", "DeploymentList"),
		"/apis/apps/v1/replicasets": list("apps/v1", "ReplicaSetList"),
		"/api/v1/events":            list("v1", "EventList"),
	}).URL
}

// fleetServer is a fake cluster that simulates whether a node that is ready or not.
func fleetServer(t *testing.T, ready string, deps ...map[string]any) string {
	t.Helper()

	return testutil.RouteServer(t, map[string]any{
		"/version":                  map[string]string{"gitVersion": "v1.36.5+rke2r1", "platform": "linux/amd64"},
		"/api":                      map[string]any{"kind": "APIVersions", "versions": []string{"v1"}},
		"/apis":                     map[string]any{"kind": "APIGroupList", "groups": []any{}},
		"/api/v1/namespaces":        list("v1", "NamespaceList"),
		"/api/v1/nodes":             list("v1", "NodeList", node("n1", ready)),
		"/api/v1/pods":              list("v1", "PodList"),
		"/apis/apps/v1/deployments": list("apps/v1", "DeploymentList", deps...),
	}).URL
}

func TestAll_ClusterInfo_ShowsEveryContext(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True"), "beta": fleetServer(t, "True")})

	out, err := run(t, "cluster", "info", "--kubeconfig", kubeconfig, "--all")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(out, "Cluster Information") != 2 {
		t.Errorf("want one section per context:\n%s", out)
	}

	for _, want := range []string{"alpha", "beta"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing context %q:\n%s", want, out)
		}
	}
}

func TestAll_Health_Table(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True"), "beta": fleetServer(t, "False")})

	out, err := run(t, "health", "--kubeconfig", kubeconfig, "-a")
	if err != nil {
		t.Fatal(err)
	}

	if strings.Count(out, "Health Assessment") != 2 || !strings.Contains(out, "Healthy") || !strings.Contains(out, "Degraded") {
		t.Errorf("want a healthy and a degraded section:\n%s", out)
	}
}

func TestAll_Health_JSONIsOneArray(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True"), "beta": fleetServer(t, "False")})

	out, err := run(t, "health", "--kubeconfig", kubeconfig, "--all", "--output", "json")
	if err != nil {
		t.Fatal(err)
	}

	var got []struct{ ClusterName, Status string }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("want one JSON array, got %q: %v", out, err)
	}

	if len(got) != 2 || got[0].ClusterName != "alpha" || got[0].Status != "Healthy" || got[1].ClusterName != "beta" || got[1].Status != "Degraded" {
		t.Errorf("got %+v", got)
	}
}

func TestAll_Health_ListsUnavailableDeployments(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True", deployment("api", 3, 1))})

	out, err := run(t, "health", "--kubeconfig", kubeconfig, "--all", "--output", "json")
	if err != nil {
		t.Fatal(err)
	}

	var got []struct {
		UnavailableDeployments []struct {
			Name              string
			AvailableReplicas int
			DesiredReplicas   int
		}
	}

	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || len(got[0].UnavailableDeployments) != 1 || got[0].UnavailableDeployments[0].Name != "api" || got[0].UnavailableDeployments[0].DesiredReplicas != 3 {
		t.Errorf("got %+v", got)
	}
}

func TestAll_UnreachableContextDoesNotHideTheOthers(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True"), "beta": "http://127.0.0.1:1"})

	out, err := run(t, "health", "--kubeconfig", kubeconfig, "--all", "--output", "json")
	if err == nil || !strings.Contains(err.Error(), "1 of 2 contexts failed: beta") {
		t.Fatalf("unexpected err: %v", err)
	}

	if cli.ExitCode(err) != 1 {
		t.Errorf("exit code = %d, want 1", cli.ExitCode(err))
	}

	var got []struct{ ClusterName string }
	if jsonErr := json.Unmarshal([]byte(out), &got); jsonErr != nil || len(got) != 1 || got[0].ClusterName != "alpha" {
		t.Errorf("the reachable context should still be reported: %q (%v)", out, jsonErr)
	}
}

func TestAll_CannotBeCombinedWithContext(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": fleetServer(t, "True")})

	for _, args := range [][]string{{"health"}, {"cluster", "info"}, {"diagnose"}} {
		_, err := run(t, append(args, "--kubeconfig", kubeconfig, "--all", "--context", "alpha")...)
		if err == nil || !strings.Contains(err.Error(), "cannot be used together") {
			t.Errorf("%v: unexpected err: %v", args, err)
		}
	}
}

func TestAll_Diagnose_FailOnAnyContext(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": diagServer(t, false), "beta": diagServer(t, true)})

	out, err := run(t, "diagnose", "--kubeconfig", kubeconfig, "--all", "--output", "json", "--fail-on", "low", "--verbose=false")
	if cli.ExitCode(err) != cli.ExitCodeFindings {
		t.Fatalf("exit code = %d (err %v), want %d", cli.ExitCode(err), err, cli.ExitCodeFindings)
	}

	var reports []json.RawMessage
	if jsonErr := json.Unmarshal([]byte(out), &reports); jsonErr != nil || len(reports) != 2 {
		t.Errorf("want both reports in one array even when the threshold trips: %q (%v)", out, jsonErr)
	}
}

func TestAll_Diagnose_CleanContextsExitZero(t *testing.T) {
	kubeconfig := testutil.WriteMultiKubeconfig(t, map[string]string{"alpha": diagServer(t, false), "beta": diagServer(t, false)})

	out, err := run(t, "diagnose", "--kubeconfig", kubeconfig, "--all", "--output", "table", "--fail-on", "info", "--verbose=false")
	if err != nil {
		t.Fatalf("clean contexts must exit 0: %v", err)
	}

	if strings.Count(out, "No issues found.") != 2 {
		t.Errorf("want a result per context:\n%s", out)
	}
}
