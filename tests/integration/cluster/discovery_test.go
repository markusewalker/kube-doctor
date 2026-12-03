package cluster_test

import (
	"context"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

func discover(t *testing.T, srv string) (*cluster.Client, error) {
	t.Helper()
	c, err := cluster.NewClient(testutil.WriteKubeconfig(t, srv, "ctx"), "")
	if err != nil {
		t.Fatal(err)
	}
	return c, nil
}

func TestDiscover(t *testing.T) {
	srv := testutil.FakeAPIServer(t, "v1.36.5+k3s1",
		nil,
		[]string{"kube-system"},
		[]testutil.FakeNode{
			{Name: "cp", Ready: "True", ProviderID: "aws:///us-east-1a/i-1",
				Labels: map[string]string{"node-role.kubernetes.io/control-plane": "", "node-role.kubernetes.io/etcd": ""}},
			{Name: "w1", Ready: "True"},
			{Name: "w2", Ready: "False"},
			{Name: "w3", Ready: "Unknown"},
			{Name: "w4"},
		})

	c, _ := discover(t, srv.URL)
	info, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if info.Version != "v1.36.5+k3s1" || info.Platform != "linux/amd64" {
		t.Errorf("version/platform: %q %q", info.Version, info.Platform)
	}
	if info.Context != "ctx" || info.Cluster != "test-cluster" || info.APIEndpoint != srv.URL {
		t.Errorf("connection info: %+v", info)
	}
	if info.TotalNodes != 5 || len(info.Nodes) != 5 {
		t.Fatalf("nodes: total=%d len=%d", info.TotalNodes, len(info.Nodes))
	}

	wantStatus := []string{"Ready", "Ready", "NotReady", "Unknown", "Unknown"}
	for i, n := range info.Nodes {
		if n.Status != wantStatus[i] {
			t.Errorf("node %s status %q, want %q", n.Name, n.Status, wantStatus[i])
		}
	}
	if info.Nodes[0].Roles != "control-plane, etcd" || info.Nodes[1].Roles != "worker" {
		t.Errorf("roles: %q / %q", info.Nodes[0].Roles, info.Nodes[1].Roles)
	}
	if info.Nodes[0].ContainerRuntime != "containerd://1.7.0" || info.Nodes[0].OSImage != "Ubuntu 26.04" {
		t.Errorf("node metadata: %+v", info.Nodes[0])
	}

	// Two nodes are Ready; the rest are not.
	if info.ReadyNodes != 2 || info.NotReadyNodes != 3 {
		t.Errorf("ready=%d notReady=%d, want 2/3", info.ReadyNodes, info.NotReadyNodes)
	}

	if info.Distribution.Name != "K3s" || info.Distribution.Confidence != "high" {
		t.Errorf("distribution: %+v", info.Distribution)
	}
	if info.Provider.Name != "AWS" {
		t.Errorf("provider: %+v", info.Provider)
	}
}

func TestDiscover_UnknownCluster(t *testing.T) {
	srv := testutil.FakeAPIServer(t, "v1.36.5", nil, []string{"default"}, nil)
	c, _ := discover(t, srv.URL)

	info, err := c.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.TotalNodes != 0 || info.ReadyNodes != 0 || info.NotReadyNodes != 0 {
		t.Errorf("node counts: %+v", info)
	}
	if info.Distribution.Name != "Unknown" || info.Provider.Name != "Self-managed / Unknown" {
		t.Errorf("detection: %+v", info)
	}
}

func TestDiscover_ServerError(t *testing.T) {
	srv := testutil.FakeAPIServer(t, "v1", nil, nil, nil)
	c, _ := discover(t, srv.URL)
	srv.Close()

	if _, err := c.Discover(context.Background()); err == nil {
		t.Fatal("expected error when API server is unreachable")
	}
}

func TestDiscover_CancelledContext(t *testing.T) {
	srv := testutil.FakeAPIServer(t, "v1", nil, nil, nil)
	c, _ := discover(t, srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Discover(ctx); err == nil {
		t.Fatal("expected error with cancelled context")
	}
}
