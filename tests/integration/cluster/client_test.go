package cluster_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func TestNewClient_ExplicitKubeconfig(t *testing.T) {
	path := testutil.WriteKubeconfig(t, "https://example.test:6443", "my-ctx")

	c, err := cluster.NewClient(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Context != "my-ctx" || c.ClusterName != "test-cluster" || c.APIEndpoint != "https://example.test:6443" {
		t.Errorf("unexpected client: %+v", c)
	}
	if c.Clientset == nil {
		t.Error("clientset is nil")
	}
}

func TestNewClient_KubeconfigEnv(t *testing.T) {
	path := testutil.WriteKubeconfig(t, "https://env.test", "env-ctx")
	t.Setenv("KUBECONFIG", path)

	c, err := cluster.NewClient("", "")
	if err != nil {
		t.Fatal(err)
	}
	if c.Context != "env-ctx" || c.APIEndpoint != "https://env.test" {
		t.Errorf("unexpected client: %+v", c)
	}
}

func TestNewClient_ContextOverride(t *testing.T) {
	path := testutil.WriteKubeconfig(t, "https://x.test", "default-ctx")
	if _, err := cluster.NewClient(path, "does-not-exist"); err == nil {
		t.Fatal("expected error for unknown context")
	}
}

func TestNewClient_Errors(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		if _, err := cluster.NewClient(filepath.Join(t.TempDir(), "nope"), ""); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("invalid yaml", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "bad")
		_ = os.WriteFile(p, []byte("::: not yaml :::\n\t- ["), 0o600)
		if _, err := cluster.NewClient(p, ""); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("no clusters", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "empty")
		_ = os.WriteFile(p, []byte("apiVersion: v1\nkind: Config\n"), 0o600)
		_, err := cluster.NewClient(p, "")
		if err == nil || !strings.Contains(err.Error(), "Kubernetes configuration") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
}
