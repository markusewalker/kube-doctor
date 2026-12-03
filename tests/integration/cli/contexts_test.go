package cli_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/tests/testutil"
)

// discovery serves just enough of the API for `cluster info`.
func discovery(t *testing.T, gitVersion string) string {
	t.Helper()

	return testutil.RouteServer(t, map[string]any{
		"/version":           map[string]string{"gitVersion": gitVersion, "platform": "linux/amd64"},
		"/api":               map[string]any{"kind": "APIVersions", "versions": []string{"v1"}},
		"/apis":              map[string]any{"kind": "APIGroupList", "groups": []any{}},
		"/api/v1/namespaces": list("v1", "NamespaceList"),
		"/api/v1/nodes":      list("v1", "NodeList", node("n1", "True")),
	}).URL
}

func twoClusterKubeconfig(t *testing.T) (path, alphaURL, betaURL string) {
	t.Helper()

	alphaURL, betaURL = discovery(t, "v1.30.0-alpha"), discovery(t, "v1.31.0-beta")
	path = testutil.WriteFile(t, "config", fmt.Sprintf(`apiVersion: v1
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
  user: {token: x}
`, alphaURL, betaURL))

	return path, alphaURL, betaURL
}

func field(out, label string) string {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), label+":"); ok {
			return strings.TrimSpace(rest)
		}
	}

	return ""
}

func TestClusterInfo_UsesTheCurrentContextByDefault(t *testing.T) {
	kc, _, betaURL := twoClusterKubeconfig(t)

	out, err := run(t, "cluster", "info", "--kubeconfig", kc)
	if err != nil {
		t.Fatal(err)
	}
	if field(out, "Context") != "beta" || field(out, "Cluster") != "cluster-beta" || field(out, "API Endpoint") != betaURL || field(out, "Kubernetes") != "v1.31.0-beta" {
		t.Errorf("should describe the current context (beta):\n%s", out)
	}
}

// The context shown must be the context used: --context used to connect to the right cluster but
// describe the kubeconfig's current one.
func TestClusterInfo_ContextFlagShowsTheSelectedContext(t *testing.T) {
	kc, alphaURL, _ := twoClusterKubeconfig(t)

	out, err := run(t, "cluster", "info", "--kubeconfig", kc, "--context", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if field(out, "Context") != "alpha" || field(out, "Cluster") != "cluster-alpha" || field(out, "API Endpoint") != alphaURL || field(out, "Kubernetes") != "v1.30.0-alpha" {
		t.Errorf("--context alpha must show alpha end to end:\n%s", out)
	}
}

func TestContextFlagDoesNotLeakBetweenRuns(t *testing.T) {
	kc, _, _ := twoClusterKubeconfig(t)

	if _, err := run(t, "cluster", "info", "--kubeconfig", kc, "--context", "alpha"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "cluster", "info", "--kubeconfig", kc)
	if err != nil || field(out, "Context") != "beta" {
		t.Errorf("a later run without --context must use the current-context again: %v\n%s", err, out)
	}
}

func TestClusterInfo_UnknownContextIsAnError(t *testing.T) {
	kc, _, _ := twoClusterKubeconfig(t)

	_, err := run(t, "cluster", "info", "--kubeconfig", kc, "--context", "gamma")
	if err == nil || !strings.Contains(err.Error(), "gamma") || !strings.Contains(err.Error(), "alpha, beta") {
		t.Errorf("the error should name the context and list the available ones: %v", err)
	}
}

// The situation that prompted this: two kubeconfig files that each name their cluster "default",
// merged. Both contexts reach the first cluster, and the CLI must say so.
func TestClusterInfo_WarnsWhenTwoContextsAreReallyOneCluster(t *testing.T) {
	url := discovery(t, "v1.30.0+k3s1")

	kc := testutil.WriteFile(t, "config", fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: mew-rke2
clusters:
- name: default
  cluster: {server: %s}
contexts:
- name: mew-k3s
  context: {cluster: default, user: default}
- name: mew-rke2
  context: {cluster: default, user: default}
users:
- name: default
  user: {token: x}
`, url))

	out, err := run(t, "cluster", "info", "--kubeconfig", kc)
	if err != nil {
		t.Fatal(err)
	}

	if field(out, "Context") != "mew-rke2" || field(out, "API Endpoint") != url {
		t.Errorf("connection:\n%s", out)
	}

	for _, want := range []string{"WARNING:", `"mew-k3s", "mew-rke2"`, "same API server", "unique name"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestClusterInfo_NoWarningForAHealthyKubeconfig(t *testing.T) {
	kc, _, _ := twoClusterKubeconfig(t)

	out, err := run(t, "cluster", "info", "--kubeconfig", kc)
	if err != nil || strings.Contains(out, "WARNING") {
		t.Errorf("%v\n%s", err, out)
	}
}
