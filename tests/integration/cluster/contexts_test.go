package cluster_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

// twoContexts is a kubeconfig with two contexts that point at different clusters.
func twoContexts(t *testing.T, current, alphaServer, betaServer string) string {
	t.Helper()

	return testutil.WriteFile(t, "config", fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %s
clusters:
- name: cluster-alpha
  cluster: {server: %s}
- name: cluster-beta
  cluster: {server: %s}
contexts:
- name: alpha
  context: {cluster: cluster-alpha, user: user-alpha}
- name: beta
  context: {cluster: cluster-beta, user: user-beta}
users:
- name: user-alpha
  user: {token: a}
- name: user-beta
  user: {token: b}
`, current, alphaServer, betaServer))
}

func TestNewClient_UsesTheFilesCurrentContext(t *testing.T) {
	path := twoContexts(t, "beta", "https://alpha.test:6443", "https://beta.test:6443")

	c, err := cluster.NewClient(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Context != "beta" || c.ClusterName != "cluster-beta" || c.APIEndpoint != "https://beta.test:6443" {
		t.Errorf("should use the current-context (beta), got %+v", c)
	}
}

// --context must change what is reported as well as what is connected to. The kubeconfig's raw
// current-context does not reflect the override, so reading it there reports the wrong context.
func TestNewClient_OverrideReportsTheSelectedContext(t *testing.T) {
	path := twoContexts(t, "beta", "https://alpha.test:6443", "https://beta.test:6443")

	c, err := cluster.NewClient(path, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if c.Context != "alpha" || c.ClusterName != "cluster-alpha" || c.APIEndpoint != "https://alpha.test:6443" {
		t.Errorf("--context alpha must report alpha, not the file's current-context: %+v", c)
	}
}

// What is reported must be what is contacted, whichever way the context was chosen.
func TestNewClient_ReportedContextIsTheOneContacted(t *testing.T) {
	alpha := testutil.VersionServer(t, "v1-alpha")
	beta := testutil.VersionServer(t, "v1-beta")
	path := twoContexts(t, "beta", alpha.URL, beta.URL)

	for _, tt := range []struct {
		name, override, wantContext, wantVersion, wantEndpoint string
	}{
		{"default is the current-context", "", "beta", "v1-beta", beta.URL},
		{"override to the other context", "alpha", "alpha", "v1-alpha", alpha.URL},
		{"override to the current context", "beta", "beta", "v1-beta", beta.URL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := cluster.NewClient(path, tt.override)
			if err != nil {
				t.Fatal(err)
			}

			version, err := c.Clientset.Discovery().ServerVersion()
			if err != nil {
				t.Fatal(err)
			}

			if version.GitVersion != tt.wantVersion {
				t.Errorf("connected to %q, want %q", version.GitVersion, tt.wantVersion)
			}
			if c.Context != tt.wantContext || c.APIEndpoint != tt.wantEndpoint {
				t.Errorf("reported %q at %q, want %q at %q", c.Context, c.APIEndpoint, tt.wantContext, tt.wantEndpoint)
			}
		})
	}
}

func TestNewClient_NoCurrentContextNeedsOneToBeChosen(t *testing.T) {
	path := twoContexts(t, `""`, "https://alpha.test:6443", "https://beta.test:6443")

	_, err := cluster.NewClient(path, "")
	if err == nil || !strings.Contains(err.Error(), "--context") {
		t.Fatalf("expected an error that tells the user to choose with --context, got %v", err)
	}

	c, err := cluster.NewClient(path, "alpha")
	if err != nil || c.Context != "alpha" {
		t.Errorf("choosing one explicitly should work: %+v, %v", c, err)
	}
}

func TestNewClient_UnknownContextNamesIt(t *testing.T) {
	path := twoContexts(t, "alpha", "https://alpha.test:6443", "https://beta.test:6443")

	_, err := cluster.NewClient(path, "gamma")
	if err == nil || !strings.Contains(err.Error(), "gamma") {
		t.Errorf("the error should name the missing context, got %v", err)
	}
}

func names(list []string) string { return strings.Join(list, ",") }

func TestListContexts_ListsSortedAndFlagsTheCurrentOne(t *testing.T) {
	path := twoContexts(t, "beta", "https://alpha.test:6443", "https://beta.test:6443")

	list, err := cluster.ListContexts(path)
	if err != nil {
		t.Fatal(err)
	}

	if list.Current != "beta" || len(list.Contexts) != 2 || list.Contexts[0].Name != "alpha" || list.Contexts[1].Name != "beta" {
		t.Fatalf("list: %+v", list)
	}

	alpha, beta := list.Contexts[0], list.Contexts[1]
	if alpha.Current || !beta.Current {
		t.Errorf("only beta is current: %+v %+v", alpha, beta)
	}
	if alpha.Cluster != "cluster-alpha" || alpha.User != "user-alpha" || alpha.Server != "https://alpha.test:6443" {
		t.Errorf("alpha: %+v", alpha)
	}
	if len(list.Warnings) != 0 {
		t.Errorf("two distinct clusters are fine: %+v", list.Warnings)
	}
}

// Credentials must never leave the kubeconfig through this listing.
func TestListContexts_CarriesNoCredentials(t *testing.T) {
	path := twoContexts(t, "alpha", "https://alpha.test:6443", "https://beta.test:6443")

	list, _ := cluster.ListContexts(path)
	dump := fmt.Sprintf("%+v", list)

	// The tokens in the fixture are "a" and "b"; the field that would hold them must not be listed.
	for _, leak := range []string{"token", "Token", "password", "client-key", "ClientKey"} {
		if strings.Contains(dump, leak) {
			t.Errorf("credentials may have leaked (%q): %s", leak, dump)
		}
	}
}

func TestListContexts_NoCurrentContext(t *testing.T) {
	path := twoContexts(t, `""`, "https://alpha.test:6443", "https://beta.test:6443")

	list, err := cluster.ListContexts(path)
	if err != nil || list.Current != "" || len(list.Contexts) != 2 || list.Contexts[0].Current || list.Contexts[1].Current {
		t.Errorf("%+v, %v", list, err)
	}
}

func TestListContexts_ResultsAreNeverNil(t *testing.T) {
	path := testutil.WriteFile(t, "config", "apiVersion: v1\nkind: Config\n")

	list, err := cluster.ListContexts(path)
	if err != nil || list.Contexts == nil || list.Warnings == nil || len(list.Contexts) != 0 {
		t.Errorf("an empty kubeconfig lists nothing, as empty arrays: %#v, %v", list, err)
	}
}

func TestListContexts_Errors(t *testing.T) {
	if _, err := cluster.ListContexts("/nonexistent/kubeconfig"); err == nil {
		t.Error("an explicit kubeconfig that does not exist is an error")
	}

	if _, err := cluster.ListContexts(testutil.WriteFile(t, "bad", "::: not yaml :::\n\t- [")); err == nil {
		t.Error("an unparseable kubeconfig is an error")
	}
}

// A kubeconfig that is simply absent is "no contexts", not a failure. KUBECONFIG is pointed at a
// missing file so the test can never read the real ~/.kube/config (client-go computes that path once
// at startup, so changing HOME in a test would not isolate it).
func TestListContexts_AbsentKubeconfigIsEmptyNotAnError(t *testing.T) {
	t.Setenv("KUBECONFIG", filepath.Join(t.TempDir(), "does-not-exist"))

	list, err := cluster.ListContexts("")
	if err != nil || len(list.Contexts) != 0 {
		t.Errorf("%+v, %v", list, err)
	}
}

// Several contexts on one cluster is normal (different namespaces, or different users).
func TestListContexts_SharingAClusterIsNotAProblemByItself(t *testing.T) {
	path := testutil.WriteFile(t, "config", `apiVersion: v1
kind: Config
current-context: dev
clusters:
- name: shared
  cluster: {server: "https://shared.test:6443"}
contexts:
- name: dev
  context: {cluster: shared, user: me, namespace: dev}
- name: prod
  context: {cluster: shared, user: me, namespace: prod}
- name: admin
  context: {cluster: shared, user: admin, namespace: dev}
users:
- name: me
  user: {token: x}
- name: admin
  user: {token: admin-token}
`)

	list, err := cluster.ListContexts(path)
	if err != nil || len(list.Warnings) != 0 {
		t.Errorf("warnings: %+v, %v", list.Warnings, err)
	}

	namespaces := map[string]string{}
	for _, c := range list.Contexts {
		namespaces[c.Name] = c.Namespace
	}
	if namespaces["dev"] != "dev" || namespaces["prod"] != "prod" || namespaces["admin"] != "dev" {
		t.Errorf("namespaces should be listed: %v", namespaces)
	}
}

func TestListContexts_IdenticalContextsAreCalledOut(t *testing.T) {
	path := testutil.WriteFile(t, "config", `apiVersion: v1
kind: Config
current-context: one
clusters:
- name: default
  cluster: {server: "https://same.test:6443"}
contexts:
- name: one
  context: {cluster: default, user: default}
- name: two
  context: {cluster: default, user: default}
- name: three
  context: {cluster: default, user: default}
users:
- name: default
  user: {token: x}
`)

	list, err := cluster.ListContexts(path)
	if err != nil || len(list.Warnings) != 1 {
		t.Fatalf("expected exactly one warning for the three identical contexts: %+v, %v", list.Warnings, err)
	}

	w := list.Warnings[0]
	if names(w.Contexts) != "one,three,two" {
		t.Errorf("contexts: %v", w.Contexts)
	}
	for _, want := range []string{`"default"`, "https://same.test:6443", "same API server", "unique"} {
		if !strings.Contains(w.Message, want) {
			t.Errorf("message should mention %q: %s", want, w.Message)
		}
	}

	if got := list.WarningsFor("two"); len(got) != 1 {
		t.Errorf("WarningsFor(two): %+v", got)
	}
	if got := list.WarningsFor("unrelated"); len(got) != 0 {
		t.Errorf("WarningsFor(unrelated): %+v", got)
	}
}

// Two kubeconfig files that each call their cluster and user "default", merged through KUBECONFIG:
// the second file's cluster and user are silently dropped, so both contexts reach the first cluster.
func TestMergedFilesThatEachNameTheirClusterDefault(t *testing.T) {
	k3s, rke2 := testutil.VersionServer(t, "v1.30.0+k3s1"), testutil.VersionServer(t, "v1.30.0+rke2r1")

	file := func(context, server string) string {
		return fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: %[1]s
clusters:
- name: default
  cluster: {server: %[2]s}
contexts:
- name: %[1]s
  context: {cluster: default, user: default}
users:
- name: default
  user: {token: x}
`, context, server)
	}

	first := testutil.WriteFile(t, "k3s-config", file("mew-k3s", k3s.URL))
	second := testutil.WriteFile(t, "rke2-config", file("mew-rke2", rke2.URL))
	t.Setenv("KUBECONFIG", first+string(os.PathListSeparator)+second)

	list, err := cluster.ListContexts("")
	if err != nil {
		t.Fatal(err)
	}

	// client-go keeps the first definition of a duplicated name, so the second file's cluster is gone.
	if list.Current != "mew-k3s" || list.Contexts[0].Server != k3s.URL || list.Contexts[1].Server != k3s.URL {
		t.Fatalf("merge outcome changed: %+v", list)
	}

	if len(list.Warnings) != 1 || names(list.Warnings[0].Contexts) != "mew-k3s,mew-rke2" {
		t.Fatalf("this is the situation the warning exists for: %+v", list.Warnings)
	}

	// And it is a real consequence, not just a label: selecting the RKE2 context reaches the k3s server.
	c, err := cluster.NewClient("", "mew-rke2")
	if err != nil {
		t.Fatal(err)
	}

	version, err := c.Clientset.Discovery().ServerVersion()
	if err != nil {
		t.Fatal(err)
	}
	if c.Context != "mew-rke2" || version.GitVersion != "v1.30.0+k3s1" {
		t.Errorf("context %q reached %q", c.Context, version.GitVersion)
	}
}

func TestListContexts_DanglingReferences(t *testing.T) {
	path := testutil.WriteFile(t, "config", `apiVersion: v1
kind: Config
current-context: ok
clusters:
- name: real
  cluster: {server: "https://real.test:6443"}
contexts:
- name: ok
  context: {cluster: real, user: me}
- name: nocluster
  context: {cluster: missing-cluster, user: me}
- name: nouser
  context: {cluster: real, user: missing-user}
- name: anonymous
  context: {cluster: real}
users:
- name: me
  user: {token: x}
`)

	list, err := cluster.ListContexts(path)
	if err != nil {
		t.Fatal(err)
	}

	msgs := map[string]string{}
	for _, w := range list.Warnings {
		msgs[names(w.Contexts)] = w.Message
	}

	if !strings.Contains(msgs["nocluster"], `"missing-cluster"`) || !strings.Contains(msgs["nocluster"], "not defined") {
		t.Errorf("a missing cluster should be reported: %v", msgs)
	}
	if !strings.Contains(msgs["nouser"], `"missing-user"`) {
		t.Errorf("a missing user should be reported: %v", msgs)
	}
	if _, warned := msgs["anonymous"]; warned {
		t.Error("a context with no user at all is legitimate (anonymous access)")
	}
	if len(list.Warnings) != 2 {
		t.Errorf("exactly the two broken contexts: %+v", list.Warnings)
	}

	for _, c := range list.Contexts {
		if c.Name == "nocluster" && c.Server != "" {
			t.Errorf("a context with no cluster has no server: %+v", c)
		}
	}
}

// Whatever ListContexts says about a context must match what NewClient will actually use.
func TestListContextsAgreesWithNewClient(t *testing.T) {
	path := twoContexts(t, "beta", "https://alpha.test:6443", "https://beta.test:6443")

	list, _ := cluster.ListContexts(path)
	for _, info := range list.Contexts {
		c, err := cluster.NewClient(path, info.Name)
		if err != nil {
			t.Fatal(err)
		}
		if c.Context != info.Name || c.ClusterName != info.Cluster || c.APIEndpoint != info.Server {
			t.Errorf("list says %+v, client says %q/%q/%q", info, c.Context, c.ClusterName, c.APIEndpoint)
		}
	}
}
