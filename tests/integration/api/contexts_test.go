package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/api"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func readyNode(name string) map[string]any {
	return map[string]any{
		"metadata": map[string]any{"name": name},
		"status": map[string]any{
			"conditions": []map[string]string{{"type": "Ready", "status": "True"}},
			"nodeInfo":   map[string]string{"osImage": "Ubuntu", "containerRuntimeVersion": "containerd://1.7"},
		},
	}
}

// fleet is two clusters that can be told apart: alpha has one node and beta has three, and their
// Kubernetes versions differ. beta is the kubeconfig's current context.
func fleet(t *testing.T) (kubeconfig string) {
	t.Helper()

	alpha, beta := routes(readyNode("a1")), routes(readyNode("b1"), readyNode("b2"), readyNode("b3"))
	alpha["/version"] = map[string]string{"gitVersion": "v1.30.0-alpha", "platform": "linux/amd64"}
	beta["/version"] = map[string]string{"gitVersion": "v1.31.0-beta", "platform": "linux/amd64"}

	return testutil.WriteFile(t, "config", fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: beta
clusters:
- name: cluster-alpha
  cluster: {server: %s}
- name: cluster-beta
  cluster: {server: %s}
contexts:
- name: alpha
  context: {cluster: cluster-alpha, user: u}
- name: beta
  context: {cluster: cluster-beta, user: u}
users:
- name: u
  user: {token: secret-token-value}
`, testutil.RouteServer(t, alpha).URL, testutil.RouteServer(t, beta).URL))
}

func withContexts(kubeconfig string) func(*api.Options) {
	return func(o *api.Options) {
		o.Contexts = func() (models.ContextList, error) { return cluster.ListContexts(kubeconfig) }
	}
}

func TestContexts_ListsThemWithoutCredentials(t *testing.T) {
	kc := fleet(t)
	srv := newAPI(t, kc, withContexts(kc))

	status, body := fetch(t, srv.URL+"/api/v1/contexts")
	if status != 200 {
		t.Fatalf("%d %s", status, body)
	}

	var got models.ContextList
	decode(t, body, &got)

	if got.Current != "beta" || len(got.Contexts) != 2 || got.Contexts[0].Name != "alpha" || !got.Contexts[1].Current {
		t.Errorf("list: %+v", got)
	}
	if got.Contexts[0].Cluster != "cluster-alpha" || !strings.HasPrefix(got.Contexts[0].Server, "http://127.0.0.1:") {
		t.Errorf("alpha: %+v", got.Contexts[0])
	}
	if strings.Contains(string(body), "secret-token-value") || strings.Contains(string(body), "token") {
		t.Errorf("credentials must never be served: %s", body)
	}
	if !strings.Contains(string(body), `"warnings":[]`) {
		t.Errorf("warnings should be an empty array, not null: %s", body)
	}
}

func TestContexts_ReportsKubeconfigProblems(t *testing.T) {
	kc := testutil.WriteFile(t, "config", `apiVersion: v1
kind: Config
current-context: mew-k3s
clusters:
- name: default
  cluster: {server: "https://one.test:6443"}
contexts:
- name: mew-k3s
  context: {cluster: default, user: default}
- name: mew-rke2
  context: {cluster: default, user: default}
users:
- name: default
  user: {token: x}
`)
	srv := newAPI(t, kc, withContexts(kc))

	_, body := fetch(t, srv.URL+"/api/v1/contexts")

	var got models.ContextList
	decode(t, body, &got)

	if len(got.Warnings) != 1 || strings.Join(got.Warnings[0].Contexts, ",") != "mew-k3s,mew-rke2" || !strings.Contains(got.Warnings[0].Message, "same API server") {
		t.Errorf("warnings: %+v", got.Warnings)
	}
}

func TestContexts_StartedWithContextMakesThatTheDefault(t *testing.T) {
	kc := fleet(t)
	srv := newAPI(t, kc, func(o *api.Options) {
		o.Contexts = func() (models.ContextList, error) {
			list, err := cluster.ListContexts(kc)
			return list.WithDefault("alpha"), err // as `kubedoctor serve --context alpha`
		}
	})

	_, body := fetch(t, srv.URL+"/api/v1/contexts")

	var got models.ContextList
	decode(t, body, &got)

	if got.Current != "alpha" || !got.Contexts[0].Current || got.Contexts[1].Current {
		t.Errorf("alpha should be the default: %+v", got)
	}
}

func TestContexts_Errors(t *testing.T) {
	t.Run("not configured", func(t *testing.T) {
		srv := newAPI(t, "/nonexistent")
		if status, body := fetch(t, srv.URL+"/api/v1/contexts"); status != http.StatusNotImplemented || errorOf(t, body) == "" {
			t.Errorf("%d %s", status, body)
		}
	})

	t.Run("kubeconfig cannot be read", func(t *testing.T) {
		srv := newAPI(t, "/nonexistent", withContexts("/nonexistent/kubeconfig"))
		if status, body := fetch(t, srv.URL+"/api/v1/contexts"); status != http.StatusInternalServerError || errorOf(t, body) == "" {
			t.Errorf("%d %s", status, body)
		}
	})

	t.Run("malformed query is rejected, not ignored", func(t *testing.T) {
		kc := fleet(t)
		srv := newAPI(t, kc, withContexts(kc))
		if status, _ := fetch(t, srv.URL+"/api/v1/contexts?a=1;b=2"); status != http.StatusBadRequest {
			t.Errorf("got %d", status)
		}
	})
}

// The point of the whole feature: the same endpoint, pointed at different contexts, must return
// different clusters' data, labelled with the context that produced it.
func TestContextParameterReachesTheSelectedCluster(t *testing.T) {
	kc := fleet(t)
	srv := newAPI(t, kc, withContexts(kc))

	type healthBody struct {
		ClusterName string
		TotalNodes  int
	}

	for _, tt := range []struct {
		query     string
		wantName  string
		wantNodes int
	}{
		{"", "beta", 3},                // the kubeconfig's current context
		{"?context=beta", "beta", 3},   // explicitly the current one
		{"?context=alpha", "alpha", 1}, // the other cluster
	} {
		status, body := fetch(t, srv.URL+"/api/v1/health"+tt.query)
		var h healthBody
		if status != 200 {
			t.Fatalf("%q: %d %s", tt.query, status, body)
		}
		decode(t, body, &h)

		if h.ClusterName != tt.wantName || h.TotalNodes != tt.wantNodes {
			t.Errorf("health%s: got %+v, want %s with %d nodes", tt.query, h, tt.wantName, tt.wantNodes)
		}
	}

	var info struct {
		Context, Cluster, Version, APIEndpoint string
		TotalNodes                             int
	}
	_, body := fetch(t, srv.URL+"/api/v1/cluster?context=alpha")
	decode(t, body, &info)
	if info.Context != "alpha" || info.Cluster != "cluster-alpha" || info.Version != "v1.30.0-alpha" || info.TotalNodes != 1 {
		t.Errorf("cluster?context=alpha: %+v", info)
	}

	var report struct{ ClusterName string }
	_, body = fetch(t, srv.URL+"/api/v1/diagnose?context=alpha")
	decode(t, body, &report)
	if report.ClusterName != "alpha" {
		t.Errorf("diagnose?context=alpha reported %q", report.ClusterName)
	}
}

func TestContextParameter_UnknownContextNamesTheChoices(t *testing.T) {
	kc := fleet(t)
	srv := newAPI(t, kc, withContexts(kc))

	status, body := fetch(t, srv.URL+"/api/v1/health?context=gamma")
	msg := errorOf(t, body)

	if status != http.StatusBadGateway || !strings.Contains(msg, "gamma") || !strings.Contains(msg, "alpha, beta") {
		t.Errorf("%d %s", status, body)
	}
}
