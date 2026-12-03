package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cli"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func event(ns, name, reason, objName string) map[string]any {
	return map[string]any{
		"metadata":       map[string]string{"namespace": ns, "name": name},
		"type":           "Warning",
		"reason":         reason,
		"message":        reason + " happened",
		"count":          4,
		"involvedObject": map[string]string{"kind": "Pod", "name": objName, "namespace": ns},
	}
}

func nsOf(it map[string]any) string {
	switch m := it["metadata"].(type) {
	case map[string]string:
		return m["namespace"]
	case map[string]any:
		s, _ := m["namespace"].(string)
		return s
	}

	return ""
}

func inNS(ns string, items ...map[string]any) []map[string]any {
	var out []map[string]any

	for _, it := range items {
		if nsOf(it) == ns {
			out = append(out, it)
		}
	}

	return out
}

type diagResult struct {
	ClusterName string
	Namespace   string
	Findings    []struct {
		ID       string
		RuleID   string
		Severity string
		Resource struct{ Kind, Name, Namespace string }
		Evidence []string
	}
	RootCauses []struct {
		Confidence       string
		ConfidenceReason string
		Reason           string
		ID               string
		Kind             string
		FindingIDs       []string
		Evidence         []string
		Resource         struct{ Kind, Name, Namespace string }
	}
	Summary struct{ Critical, High, Medium, Low, Info, Total int }
}

func diagCluster(t *testing.T) string {
	t.Helper()

	crash := crashLoopPod("api")
	crash["metadata"] = map[string]string{"name": "api", "namespace": "team-a"}

	healthy := pod("web", "Running", 0)
	healthy["metadata"] = map[string]string{"name": "web", "namespace": "team-b"}

	broken := deployment("db", 2, 0)
	broken["metadata"] = map[string]string{"name": "db", "namespace": "team-b"}

	dbPod := map[string]any{
		"metadata": map[string]any{"name": "db-1", "namespace": "team-b",
			"ownerReferences": []map[string]string{{"apiVersion": "apps/v1", "kind": "ReplicaSet", "name": "db-rs", "uid": "u1"}}},
		"status": map[string]any{"phase": "Pending", "containerStatuses": []map[string]any{{
			"name": "db", "state": map[string]any{"waiting": map[string]string{"reason": "ImagePullBackOff", "message": "pull access denied"}},
		}}},
	}

	dbRS := map[string]any{"metadata": map[string]any{"name": "db-rs", "namespace": "team-b",
		"ownerReferences": []map[string]string{{"apiVersion": "apps/v1", "kind": "Deployment", "name": "db", "uid": "u2"}}}}
	replicaSets := []map[string]any{dbRS}

	pods := []map[string]any{crash, healthy, dbPod}
	deps := []map[string]any{broken}
	events := []map[string]any{event("team-a", "e1", "BackOff", "api")}

	routes := map[string]any{
		"/api/v1/nodes":                               list("v1", "NodeList", node("n1", "True")),
		"/api/v1/pods":                                list("v1", "PodList", pods...),
		"/api/v1/namespaces/team-a/pods":              list("v1", "PodList", inNS("team-a", pods...)...),
		"/api/v1/namespaces/team-b/pods":              list("v1", "PodList", inNS("team-b", pods...)...),
		"/apis/apps/v1/deployments":                   list("apps/v1", "DeploymentList", deps...),
		"/apis/apps/v1/namespaces/team-a/deployments": list("apps/v1", "DeploymentList"),
		"/apis/apps/v1/namespaces/team-b/deployments": list("apps/v1", "DeploymentList", deps...),
		"/apis/apps/v1/replicasets":                   list("apps/v1", "ReplicaSetList", replicaSets...),
		"/apis/apps/v1/namespaces/team-a/replicasets": list("apps/v1", "ReplicaSetList"),
		"/apis/apps/v1/namespaces/team-b/replicasets": list("apps/v1", "ReplicaSetList", replicaSets...),
		"/api/v1/events":                              list("v1", "EventList", events...),
		"/api/v1/namespaces/team-a/events":            list("v1", "EventList", events...),
		"/api/v1/namespaces/team-b/events":            list("v1", "EventList"),
	}

	return testutil.WriteKubeconfig(t, testutil.RouteServer(t, routes).URL, "diag-ctx")
}

func diagnose(t *testing.T, cluster string, ns, output, minSev, failOn string) (string, error) {
	t.Helper()
	return run(t, "diagnose", "--kubeconfig", cluster, "--namespace", ns, "--output", output, "--min-severity", minSev, "--fail-on", failOn, "--verbose=false")
}

// diagnoseVerbose is diagnose with --verbose, for tests that assert on the full-detail table.
func diagnoseVerbose(t *testing.T, cluster string, ns, minSev string) (string, error) {
	t.Helper()
	return run(t, "diagnose", "--kubeconfig", cluster, "--namespace", ns, "--output", "table", "--min-severity", minSev, "--fail-on", "", "--verbose")
}

func parseDiag(t *testing.T, out string) diagResult {
	t.Helper()
	var r diagResult

	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}

	return r
}

func TestDiagnose_JSON_AllNamespaces(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "json", "info", "")
	if err != nil {
		t.Fatal(err)
	}

	r := parseDiag(t, out)

	if r.ClusterName != "diag-ctx" || r.Summary.Total != 2 || r.Summary.Critical != 2 {
		t.Fatalf("unexpected report: %+v", r)
	}

	if r.Findings[0].RuleID != "pod-crashloop" || r.Findings[0].Resource.Name != "api" || r.Findings[1].RuleID != "deployment-unavailable" {
		t.Errorf("findings: %+v", r.Findings)
	}

	if !strings.Contains(strings.Join(r.Findings[0].Evidence, "\n"), "BackOff (x4)") {
		t.Errorf("event evidence missing: %v", r.Findings[0].Evidence)
	}
}

func TestDiagnose_NamespaceFilter(t *testing.T) {
	cluster := diagCluster(t)

	out, err := diagnose(t, cluster, "team-a", "json", "info", "")
	if err != nil {
		t.Fatal(err)
	}

	r := parseDiag(t, out)
	if r.Namespace != "team-a" || r.Summary.Total != 1 || r.Findings[0].Resource.Namespace != "team-a" {
		t.Errorf("team-a: %+v", r)
	}

	out, _ = diagnose(t, cluster, "team-b", "json", "info", "")
	if r := parseDiag(t, out); r.Summary.Total != 1 || r.Findings[0].RuleID != "deployment-unavailable" {
		t.Errorf("team-b: %+v", r)
	}
}

func TestDiagnose_MinSeverity(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "json", "critical", "")
	if err != nil || parseDiag(t, out).Summary.Total != 2 {
		t.Fatalf("critical should keep both: %v %s", err, out)
	}
}

func TestDiagnose_FailOn(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "json", "info", "high")
	if cli.ExitCode(err) != cli.ExitCodeFindings {
		t.Fatalf("expected exit code %d, got err=%v", cli.ExitCodeFindings, err)
	}

	if parseDiag(t, out).Summary.Total != 2 {
		t.Error("report must still be printed when --fail-on triggers")
	}
}

func mediumOnlyCluster(t *testing.T) string {
	t.Helper()
	routes := map[string]any{
		"/api/v1/nodes":             list("v1", "NodeList", node("n", "True")),
		"/api/v1/pods":              list("v1", "PodList"),
		"/apis/apps/v1/deployments": list("apps/v1", "DeploymentList", deployment("d", 3, 2)),
		"/apis/apps/v1/replicasets": list("apps/v1", "ReplicaSetList"),
		"/api/v1/events":            list("v1", "EventList"),
	}
	return testutil.WriteKubeconfig(t, testutil.RouteServer(t, routes).URL, "medium")
}

func TestDiagnose_FailOnThreshold(t *testing.T) {
	cluster := mediumOnlyCluster(t)

	if _, err := diagnose(t, cluster, "", "json", "info", "high"); err != nil {
		t.Errorf("medium finding must not trip --fail-on high: %v", err)
	}

	if _, err := diagnose(t, cluster, "", "json", "info", "medium"); cli.ExitCode(err) != cli.ExitCodeFindings {
		t.Errorf("medium finding must trip --fail-on medium, got %v", err)
	}
}

func TestDiagnose_FailOnIgnoresMinSeverity(t *testing.T) {
	out, err := diagnose(t, mediumOnlyCluster(t), "", "json", "high", "medium")
	if cli.ExitCode(err) != cli.ExitCodeFindings {
		t.Fatalf("got %v", err)
	}

	if r := parseDiag(t, out); r.Summary.Total != 0 {
		t.Errorf("report should be filtered to zero findings: %+v", r)
	}
}

func TestDiagnose_NoFindingsExitsZero(t *testing.T) {
	routes := map[string]any{
		"/api/v1/nodes":             list("v1", "NodeList", node("n", "True")),
		"/api/v1/pods":              list("v1", "PodList"),
		"/apis/apps/v1/deployments": list("apps/v1", "DeploymentList"),
		"/apis/apps/v1/replicasets": list("apps/v1", "ReplicaSetList"),
		"/api/v1/events":            list("v1", "EventList"),
	}

	cluster := testutil.WriteKubeconfig(t, testutil.RouteServer(t, routes).URL, "clean")

	out, err := diagnose(t, cluster, "", "table", "info", "info")
	if err != nil {
		t.Fatalf("clean cluster must exit 0: %v", err)
	}

	if !strings.Contains(out, "No issues found.") {
		t.Errorf("got:\n%s", out)
	}
}

func TestDiagnose_Table(t *testing.T) {
	out, err := diagnoseVerbose(t, diagCluster(t), "", "info")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"Diagnostic Findings", "diag-ctx", "[CRITICAL]", "Pod team-a/api", "Deployment team-b/db", "pod-crashloop"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDiagnose_FormatAlias(t *testing.T) {
	cluster := diagCluster(t)
	out, err := run(t, "diagnose", "--kubeconfig", cluster, "--namespace", "", "--format", "json", "--min-severity", "info", "--fail-on", "")
	if err != nil || !json.Valid([]byte(out)) {
		t.Errorf("err=%v out=%q", err, out)
	}
}

func TestDiagnose_InvalidFlags(t *testing.T) {
	cluster := diagCluster(t)
	for name, args := range map[string][]string{
		"output":       {"--output", "yaml", "--min-severity", "info", "--fail-on", ""},
		"min-severity": {"--output", "json", "--min-severity", "bogus", "--fail-on", ""},
		"fail-on":      {"--output", "json", "--min-severity", "info", "--fail-on", "bogus"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, append([]string{"diagnose", "--kubeconfig", cluster, "--namespace", ""}, args...)...)
			if err == nil || cli.ExitCode(err) != 1 {
				t.Errorf("expected generic failure, got %v", err)
			}
		})
	}
}

func TestDiagnose_APIFailure(t *testing.T) {
	cluster := testutil.WriteKubeconfig(t, "http://127.0.0.1:1", "x")
	if _, err := diagnose(t, cluster, "", "json", "info", ""); cli.ExitCode(err) != 1 {
		t.Errorf("got %v", err)
	}
}

func causeByKind(r diagResult, kind string) (idx int, ok bool) {
	for i, c := range r.RootCauses {
		if c.Kind == kind {
			return i, true
		}
	}

	return 0, false
}

func TestDiagnose_RootCauses(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "json", "info", "")
	if err != nil {
		t.Fatal(err)
	}

	r := parseDiag(t, out)

	i, ok := causeByKind(r, "ImagePullFailure")
	if !ok {
		t.Fatalf("expected an ImagePullFailure cause: %+v", r.RootCauses)
	}

	c := r.RootCauses[i]
	if c.Resource.Name != "db-1" || len(c.FindingIDs) != 1 || c.FindingIDs[0] != "deployment-unavailable:Deployment/team-b/db" {
		t.Errorf("image pull cause: %+v", c)
	}

	if !strings.Contains(strings.Join(c.Evidence, "\n"), "pull access denied") {
		t.Errorf("evidence: %v", c.Evidence)
	}

	if c.Confidence != "medium" || c.ConfidenceReason == "" {
		t.Errorf("confidence: %q (%q)", c.Confidence, c.ConfidenceReason)
	}

	if !strings.Contains(c.Reason, "pull access denied") {
		t.Errorf("JSON should carry the key reason: %q", c.Reason)
	}

	j, ok := causeByKind(r, "ApplicationCrash")
	if !ok || r.RootCauses[j].FindingIDs[0] != "pod-crashloop:Pod/team-a/api" {
		t.Errorf("crash cause: %+v", r.RootCauses)
	}

	for _, f := range r.Findings {
		if f.ID == "" {
			t.Errorf("finding without ID: %+v", f)
		}
	}
}

func TestDiagnose_RootCausesFollowNamespaceFilter(t *testing.T) {
	out, _ := diagnose(t, diagCluster(t), "team-a", "json", "info", "")
	r := parseDiag(t, out)
	if len(r.RootCauses) != 1 || r.RootCauses[0].Kind != "ApplicationCrash" {
		t.Errorf("team-a should only have the crash cause: %+v", r.RootCauses)
	}
}

func TestDiagnose_Table_ShowsRootCauses(t *testing.T) {
	out, err := diagnoseVerbose(t, diagCluster(t), "", "info")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"Probable cause:", "ROOT CAUSES", "Confidence: medium (", "medium confidence]", "ImagePullFailure", "Located at: Pod team-b/db-1", "deployment-unavailable:Deployment/team-b/db"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}
