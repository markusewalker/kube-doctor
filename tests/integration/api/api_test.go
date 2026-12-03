package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/api"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func list(apiVersion, kind string, items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{"kind": kind, "apiVersion": apiVersion, "items": items}
}

func nsMeta(ns, name string, extra map[string]any) map[string]any {
	m := map[string]any{"name": name, "namespace": ns}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// routes serves a small cluster: a k3s node, a deployment (shop/db) whose pod cannot pull its image,
// and a crash-looping pod in another namespace.
func routes(nodes ...map[string]any) map[string]any {
	owner := func(kind, name string) map[string]any {
		return map[string]any{"ownerReferences": []map[string]string{{"apiVersion": "apps/v1", "kind": kind, "name": name, "uid": "u"}}}
	}

	node := map[string]any{
		"metadata": map[string]any{"name": "n1", "labels": map[string]string{"node-role.kubernetes.io/control-plane": ""}},
		"status": map[string]any{
			"conditions": []map[string]string{{"type": "Ready", "status": "True"}},
			"nodeInfo":   map[string]string{"osImage": "Ubuntu", "containerRuntimeVersion": "containerd://1.7"},
		},
	}
	if nodes == nil {
		nodes = []map[string]any{node}
	}

	dbDeploy := map[string]any{"metadata": nsMeta("shop", "db", nil), "spec": map[string]any{"replicas": 2}, "status": map[string]any{"availableReplicas": 0}}
	dbRS := map[string]any{"metadata": nsMeta("shop", "db-rs", owner("Deployment", "db"))}
	dbPod := map[string]any{
		"metadata": nsMeta("shop", "db-1", owner("ReplicaSet", "db-rs")),
		"status": map[string]any{"phase": "Pending", "containerStatuses": []map[string]any{{
			"name": "db", "state": map[string]any{"waiting": map[string]string{"reason": "ImagePullBackOff", "message": `Back-off pulling image "db:typo": pull access denied`}},
		}}},
	}
	crashPod := map[string]any{
		"metadata": nsMeta("other", "api", nil),
		"status": map[string]any{"phase": "Running", "containerStatuses": []map[string]any{{
			"name": "app", "restartCount": 6, "state": map[string]any{"waiting": map[string]string{"reason": "CrashLoopBackOff"}},
		}}},
	}

	return map[string]any{
		"/version":                     map[string]string{"gitVersion": "v1.30.1+k3s1", "platform": "linux/amd64"},
		"/api":                         map[string]any{"kind": "APIVersions", "versions": []string{"v1"}},
		"/apis":                        map[string]any{"kind": "APIGroupList", "groups": []any{}},
		"/api/v1/namespaces":           list("v1", "NamespaceList"),
		"/api/v1/nodes":                list("v1", "NodeList", nodes...),
		"/api/v1/pods":                 list("v1", "PodList", dbPod, crashPod),
		"/api/v1/namespaces/shop/pods": list("v1", "PodList", dbPod),
		"/apis/apps/v1/deployments":    list("apps/v1", "DeploymentList", dbDeploy),
		"/apis/apps/v1/namespaces/shop/deployments": list("apps/v1", "DeploymentList", dbDeploy),
		"/apis/apps/v1/replicasets":                 list("apps/v1", "ReplicaSetList", dbRS),
		"/apis/apps/v1/namespaces/shop/replicasets": list("apps/v1", "ReplicaSetList", dbRS),
		"/api/v1/events":                            list("v1", "EventList"),
		"/api/v1/namespaces/shop/events":            list("v1", "EventList"),
	}
}

func newAPI(t *testing.T, kubeconfig string, opts ...func(*api.Options)) *httptest.Server {
	t.Helper()

	o := api.Options{ClientFor: func(contextName string) (*cluster.Client, error) {
		return cluster.NewClient(kubeconfig, contextName)
	}}
	for _, f := range opts {
		f(&o)
	}

	srv := httptest.NewServer(api.NewHandler(o))
	t.Cleanup(srv.Close)
	return srv
}

func serveCluster(t *testing.T, r map[string]any) *httptest.Server {
	t.Helper()
	return newAPI(t, testutil.WriteKubeconfig(t, testutil.RouteServer(t, r).URL, "ctx"))
}

func fetch(t *testing.T, url string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func decode(t *testing.T, body []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("invalid JSON %q: %v", body, err)
	}
}

func errorOf(t *testing.T, body []byte) string {
	t.Helper()
	var e struct{ Error string }
	decode(t, body, &e)
	return e.Error
}

func TestHealthz_NeedsNoCluster(t *testing.T) {
	srv := newAPI(t, "/nonexistent/kubeconfig")
	status, body := fetch(t, srv.URL+"/healthz")
	if status != 200 || !strings.Contains(string(body), `"ok"`) {
		t.Errorf("%d %s", status, body)
	}
}

func TestCluster(t *testing.T) {
	srv := serveCluster(t, routes())

	status, body := fetch(t, srv.URL+"/api/v1/cluster")
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}

	var info struct {
		Context      string
		Cluster      string
		Version      string
		Distribution struct{ Name, Confidence string }
		Nodes        []struct{ Name, Roles, Status string }
		ReadyNodes   int
	}
	decode(t, body, &info)

	if info.Context != "ctx" || info.Version != "v1.30.1+k3s1" || info.Distribution.Name != "K3s" || info.ReadyNodes != 1 {
		t.Errorf("info: %+v", info)
	}
	if len(info.Nodes) != 1 || info.Nodes[0].Name != "n1" || info.Nodes[0].Roles != "control-plane" || info.Nodes[0].Status != "Ready" {
		t.Errorf("nodes: %+v", info.Nodes)
	}
}

func TestCluster_NodesIsAnEmptyArrayNotNull(t *testing.T) {
	r := routes()
	r["/api/v1/nodes"] = list("v1", "NodeList")
	srv := serveCluster(t, r)

	_, body := fetch(t, srv.URL+"/api/v1/cluster")
	if !strings.Contains(string(body), `"nodes":[]`) {
		t.Errorf("nodes must be [] for clients that iterate over it: %s", body)
	}
}

func TestHealth(t *testing.T) {
	srv := serveCluster(t, routes())

	status, body := fetch(t, srv.URL+"/api/v1/health")
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}

	var h struct {
		ClusterName                                         string
		Status                                              string
		TotalNodes, ReadyNodes, TotalPods, CrashLoopingPods int
	}
	decode(t, body, &h)

	if h.ClusterName != "ctx" || h.Status != "Degraded" || h.TotalNodes != 1 || h.ReadyNodes != 1 || h.TotalPods != 2 || h.CrashLoopingPods != 1 {
		t.Errorf("health: %+v", h)
	}
}

type diagnosis struct {
	ClusterName string
	Namespace   string
	Findings    []struct {
		ID, RuleID, Severity string
		Resource             struct{ Kind, Namespace, Name string }
	}
	RootCauses []struct {
		Kind, Reason, Confidence string
		FindingIDs               []string
		Remediations             []struct {
			Commands []struct{ Verb, Resource, Name, Namespace string }
		}
	}
	Summary struct{ Critical, High, Medium, Low, Info, Total int }
}

func diagnoseAt(t *testing.T, srv *httptest.Server, query string) diagnosis {
	t.Helper()
	status, body := fetch(t, srv.URL+"/api/v1/diagnose"+query)
	if status != 200 {
		t.Fatalf("%s: %d %s", query, status, body)
	}
	var d diagnosis
	decode(t, body, &d)
	return d
}

func TestDiagnose_FullReport(t *testing.T) {
	d := diagnoseAt(t, serveCluster(t, routes()), "")

	if d.ClusterName != "ctx" || d.Summary.Total != 2 || d.Summary.Critical != 2 {
		t.Fatalf("report: %+v", d)
	}
	for _, f := range d.Findings {
		if f.ID == "" || f.RuleID == "" {
			t.Errorf("finding missing IDs: %+v", f)
		}
	}

	kinds := map[string]int{}
	for i, c := range d.RootCauses {
		kinds[c.Kind] = i
	}
	pull, ok := kinds["ImagePullFailure"]
	if !ok {
		t.Fatalf("expected an ImagePullFailure cause: %+v", d.RootCauses)
	}

	c := d.RootCauses[pull]
	if !strings.Contains(c.Reason, `db:typo`) || c.Confidence == "" || len(c.FindingIDs) != 1 {
		t.Errorf("cause: %+v", c)
	}
	if len(c.Remediations) == 0 || len(c.Remediations[0].Commands) == 0 {
		t.Fatalf("remediations: %+v", c.Remediations)
	}
	if cmd := c.Remediations[0].Commands[0]; cmd.Verb != "describe" || cmd.Name != "db-1" || cmd.Namespace != "shop" {
		t.Errorf("command not pre-filled: %+v", cmd)
	}
}

func TestDiagnose_NamespaceAndSeverityParameters(t *testing.T) {
	srv := serveCluster(t, routes())

	d := diagnoseAt(t, srv, "?namespace=shop")
	if d.Namespace != "shop" || d.Summary.Total != 1 || d.Findings[0].Resource.Name != "db" {
		t.Errorf("namespace filter: %+v", d)
	}

	if d := diagnoseAt(t, srv, "?minSeverity=critical"); d.Summary.Total != 2 {
		t.Errorf("critical keeps both: %+v", d.Summary)
	}
	if d := diagnoseAt(t, srv, "?minSeverity=HIGH&namespace=shop"); d.Summary.Total != 1 {
		t.Errorf("case-insensitive severity: %+v", d.Summary)
	}
}

func TestDiagnose_RejectsBadParameters(t *testing.T) {
	srv := serveCluster(t, routes())

	bad := map[string]string{
		"uppercase namespace":     "?namespace=Bad",
		"underscore namespace":    "?namespace=bad_ns",
		"path traversal":          "?namespace=../kube-system",
		"slash namespace":         "?namespace=a/b",
		"space namespace":         "?namespace=a%20b",
		"injection namespace":     "?namespace=x;rm",
		"leading hyphen":          "?namespace=-x",
		"too long namespace":      "?namespace=" + strings.Repeat("a", 64),
		"unknown severity":        "?minSeverity=urgent",
		"severity injection":      "?minSeverity=high%3Bdrop",
		"control char in context": "?context=a%00b",
		"newline in context":      "?context=a%0Ab",
		"huge context":            "?context=" + strings.Repeat("a", 254),
	}
	for name, q := range bad {
		status, body := fetch(t, srv.URL+"/api/v1/diagnose"+q)
		if status != http.StatusBadRequest || errorOf(t, body) == "" {
			t.Errorf("%s: got %d %s, want 400 with an error", name, status, body)
		}
	}
}

func TestContextParameter(t *testing.T) {
	srv := serveCluster(t, routes())

	if status, _ := fetch(t, srv.URL+"/api/v1/health?context=ctx"); status != 200 {
		t.Errorf("a known context should work, got %d", status)
	}

	status, body := fetch(t, srv.URL+"/api/v1/health?context=does-not-exist")
	if status != http.StatusBadGateway || errorOf(t, body) == "" {
		t.Errorf("unknown context: %d %s", status, body)
	}

	// Contexts routinely contain these characters (EKS ARNs, user@cluster).
	status, _ = fetch(t, srv.URL+"/api/v1/health?context=arn%3Aaws%3Aeks%3Aus-east-1%3A123%3Acluster%2Fprod")
	if status != http.StatusBadGateway {
		t.Errorf("a well-formed but unknown context is a client error from the cluster side, got %d", status)
	}
}

func TestUnreachableCluster(t *testing.T) {
	srv := newAPI(t, testutil.WriteKubeconfig(t, "http://127.0.0.1:1", "dead"))

	for _, path := range []string{"/api/v1/cluster", "/api/v1/health", "/api/v1/diagnose"} {
		status, body := fetch(t, srv.URL+path)
		if status != http.StatusBadGateway || errorOf(t, body) == "" {
			t.Errorf("%s: %d %s", path, status, body)
		}
	}
}

func TestMissingKubeconfig(t *testing.T) {
	srv := newAPI(t, "/nonexistent/kubeconfig")
	if status, body := fetch(t, srv.URL+"/api/v1/health"); status != http.StatusBadGateway || errorOf(t, body) == "" {
		t.Errorf("%d %s", status, body)
	}
}

// The API must never change the cluster: nothing it does may reach the API server with a write verb.
func TestOnlyReadRequestsReachTheCluster(t *testing.T) {
	var methods []string
	inner := testutil.RouteServer(t, routes())

	spy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		proxy, _ := http.NewRequest(r.Method, inner.URL+r.URL.RequestURI(), r.Body)
		resp, err := http.DefaultClient.Do(proxy)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = resp.Body.Close() }()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer spy.Close()

	srv := newAPI(t, testutil.WriteKubeconfig(t, spy.URL, "ctx"))
	for _, p := range []string{"/api/v1/cluster", "/api/v1/health", "/api/v1/diagnose"} {
		fetch(t, srv.URL+p)
	}

	if len(methods) == 0 {
		t.Fatal("no requests reached the cluster")
	}
	for _, m := range methods {
		if m != http.MethodGet {
			t.Errorf("cluster received a %s request", m)
		}
	}
}

func TestLoggerReceivesRequests(t *testing.T) {
	var buf bytes.Buffer
	kc := testutil.WriteKubeconfig(t, testutil.RouteServer(t, routes()).URL, "ctx")
	srv := newAPI(t, kc, func(o *api.Options) { o.Logger = log.New(&buf, "", 0) })

	fetch(t, srv.URL+"/api/v1/health")
	if !strings.Contains(buf.String(), "GET /api/v1/health 200") {
		t.Errorf("log: %q", buf.String())
	}
}
