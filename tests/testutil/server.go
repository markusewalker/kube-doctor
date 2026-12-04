package testutil

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// WriteKubeconfig writes a kubeconfig pointing at server with the given context name.
func WriteKubeconfig(t *testing.T, server, contextName string) string {
	t.Helper()
	cfg := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %[2]s
clusters:
- name: test-cluster
  cluster:
    server: %[1]s
contexts:
- name: %[2]s
  context:
    cluster: test-cluster
    user: test-user
users:
- name: test-user
  user:
    token: abc
`, server, contextName)
	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// WriteMultiKubeconfig writes a kubeconfig with one context per entry (context name to server URL). The
// current context is the alphabetically first.
func WriteMultiKubeconfig(t *testing.T, servers map[string]string) string {
	t.Helper()

	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}

	sort.Strings(names)

	var cfg strings.Builder
	cfg.WriteString("apiVersion: v1\nkind: Config\ncurrent-context: ")
	cfg.WriteString(names[0])
	cfg.WriteString("\nclusters:\n")

	for _, name := range names {
		fmt.Fprintf(&cfg, "- name: %[1]s-cluster\n  cluster:\n    server: %[2]s\n", name, servers[name])
	}

	cfg.WriteString("contexts:\n")
	for _, name := range names {
		fmt.Fprintf(&cfg, "- name: %[1]s\n  context:\n    cluster: %[1]s-cluster\n    user: test-user\n", name)
	}

	cfg.WriteString("users:\n- name: test-user\n  user:\n    token: abc\n")

	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := os.WriteFile(path, []byte(cfg.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

type FakeNode struct {
	Name       string
	Labels     map[string]string
	ProviderID string
	Ready      string
}

// FakeAPIServer serves the minimal set of endpoints used by Discover.
func FakeAPIServer(t *testing.T, gitVersion string, groups, namespaces []string, nodes []FakeNode) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"gitVersion": gitVersion, "platform": "linux/amd64"})
	})

	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"kind": "APIVersions", "versions": []string{"v1"}})
	})

	mux.HandleFunc("/apis", func(w http.ResponseWriter, r *http.Request) {
		var gs []map[string]any
		for _, g := range groups {
			gs = append(gs, map[string]any{
				"name":     g,
				"versions": []map[string]string{{"groupVersion": g + "/v1", "version": "v1"}},
			})
		}
		writeJSON(w, map[string]any{"kind": "APIGroupList", "groups": gs})
	})

	mux.HandleFunc("/api/v1/namespaces", func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		for _, n := range namespaces {
			items = append(items, map[string]any{"metadata": map[string]string{"name": n}})
		}
		writeJSON(w, map[string]any{"kind": "NamespaceList", "apiVersion": "v1", "items": items})
	})

	mux.HandleFunc("/api/v1/nodes", func(w http.ResponseWriter, r *http.Request) {
		var items []map[string]any
		for _, n := range nodes {
			status := map[string]any{
				"nodeInfo": map[string]string{
					"osImage":                 "Ubuntu 26.04",
					"containerRuntimeVersion": "containerd://1.7.0",
				},
			}
			if n.Ready != "" {
				status["conditions"] = []map[string]string{{"type": "Ready", "status": n.Ready}}
			}
			items = append(items, map[string]any{
				"metadata": map[string]any{"name": n.Name, "labels": n.Labels},
				"spec":     map[string]string{"providerID": n.ProviderID},
				"status":   status,
			})
		}
		writeJSON(w, map[string]any{"kind": "NodeList", "apiVersion": "v1", "items": items})
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

// RouteServer serves the given path -> JSON body routes; unknown paths return 404.
func RouteServer(t *testing.T, routes map[string]any) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	for path, body := range routes {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, body) })
	}

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

// WriteFile writes content to a new file called name in a fresh temp directory and returns its path.
func WriteFile(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// VersionServer is a fake API server that answers /version with the given git version, so a test can
// tell which server a client really talked to.
func VersionServer(t *testing.T, gitVersion string) *httptest.Server {
	t.Helper()

	return RouteServer(t, map[string]any{
		"/version": map[string]string{"gitVersion": gitVersion, "platform": "linux/amd64"},
	})
}
