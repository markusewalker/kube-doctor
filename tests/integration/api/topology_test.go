package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/tests/testutil"
)

type topologyNode struct {
	ID, Kind, Name, Namespace, Status, Detail string
	Findings                                  []struct{ ID, Severity, Title string }
}

type topologyBody struct {
	ClusterName string
	Namespace   string
	View        string
	Omitted     int
	Nodes       []topologyNode
	Edges       []struct{ From, Kind, To string }
}

func (b topologyBody) node(id string) (topologyNode, bool) {
	for _, n := range b.Nodes {
		if n.ID == id {
			return n, true
		}
	}

	return topologyNode{}, false
}

func (b topologyBody) has(id string) bool { _, ok := b.node(id); return ok }

func (b topologyBody) edge(from, kind, to string) bool {
	for _, e := range b.Edges {
		if e.From == from && e.Kind == kind && e.To == to {
			return true
		}
	}

	return false
}

func getTopology(t *testing.T, base, query string) topologyBody {
	t.Helper()

	status, body := fetch(t, base+"/api/v1/topology"+query)
	if status != 200 {
		t.Fatalf("%s: %d %s", query, status, body)
	}

	var tp topologyBody
	decode(t, body, &tp)

	return tp
}

func TestTopology_DefaultViewShowsWhatTheFindingsInvolve(t *testing.T) {
	tp := getTopology(t, serveCluster(t, routes()).URL, "")

	// routes() has a deployment whose pod cannot pull its image, and a crash-looping pod.
	for _, id := range []string{"Deployment/shop/db", "ReplicaSet/shop/db-rs", "Pod/shop/db-1", "Pod/other/api"} {
		if !tp.has(id) {
			t.Errorf("missing %s in %+v", id, tp.Nodes)
		}
	}

	if tp.View != "findings" || tp.ClusterName != "ctx" || tp.Omitted != 0 {
		t.Errorf("metadata: %+v", tp)
	}
	if !tp.edge("Deployment/shop/db", "owns", "ReplicaSet/shop/db-rs") || !tp.edge("ReplicaSet/shop/db-rs", "owns", "Pod/shop/db-1") {
		t.Errorf("the ownership chain should be joined: %+v", tp.Edges)
	}
}

func TestTopology_NodesCarryTheirHealthAndFindings(t *testing.T) {
	tp := getTopology(t, serveCluster(t, routes()).URL, "")

	deployment, _ := tp.node("Deployment/shop/db")
	if deployment.Status != "critical" || deployment.Detail != "0 of 2 available" {
		t.Errorf("deployment: %+v", deployment)
	}
	if len(deployment.Findings) != 1 || deployment.Findings[0].Title != "Deployment has unavailable replicas" || deployment.Findings[0].Severity != "critical" {
		t.Errorf("the finding about the deployment should travel with it: %+v", deployment.Findings)
	}

	crash, _ := tp.node("Pod/other/api")
	if crash.Status != "critical" || crash.Detail != "CrashLoopBackOff" || len(crash.Findings) != 1 {
		t.Errorf("crash-looping pod: %+v", crash)
	}

	pull, _ := tp.node("Pod/shop/db-1")
	if pull.Status != "critical" || pull.Detail != "ImagePullBackOff" {
		t.Errorf("image pull pod: %+v", pull)
	}
}

func TestTopology_EverythingViewIncludesTheNodes(t *testing.T) {
	tp := getTopology(t, serveCluster(t, routes()).URL, "?view=all")

	if tp.View != "all" || !tp.has("Node/n1") {
		t.Errorf("%+v", tp)
	}
}

func TestTopology_NamespaceLimitsWhatIsShown(t *testing.T) {
	tp := getTopology(t, serveCluster(t, routes()).URL, "?namespace=shop")

	if tp.Namespace != "shop" || !tp.has("Deployment/shop/db") || tp.has("Pod/other/api") {
		t.Errorf("the other namespace should be left out: %+v", tp.Nodes)
	}
}

func TestTopology_RejectsBadParameters(t *testing.T) {
	srv := serveCluster(t, routes())

	for name, q := range map[string]string{
		"unknown view":        "?view=everything",
		"view injection":      "?view=all%3Bx",
		"uppercase namespace": "?namespace=Bad",
		"path traversal":      "?namespace=../x",
		"malformed query":     "?a=1;b=2",
		"control char":        "?context=a%00b",
	} {
		if status, body := fetch(t, srv.URL+"/api/v1/topology"+q); status != http.StatusBadRequest || errorOf(t, body) == "" {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
}

func TestTopology_ContextParameterReachesTheSelectedCluster(t *testing.T) {
	kc := fleet(t) // alpha has node a1; beta (the default) has b1, b2 and b3
	srv := newAPI(t, kc)

	beta := getTopology(t, srv.URL, "?view=all")
	alpha := getTopology(t, srv.URL, "?view=all&context=alpha")

	if !beta.has("Node/b1") || beta.has("Node/a1") || beta.ClusterName != "beta" {
		t.Errorf("default context: %v", ids(beta))
	}
	if !alpha.has("Node/a1") || alpha.has("Node/b1") || alpha.ClusterName != "alpha" {
		t.Errorf("alpha: %v", ids(alpha))
	}
}

func ids(tp topologyBody) []string {
	out := []string{}
	for _, n := range tp.Nodes {
		out = append(out, n.ID)
	}

	return out
}

func TestTopology_ClusterProblems(t *testing.T) {
	t.Run("unreachable", func(t *testing.T) {
		srv := newAPI(t, testutil.WriteKubeconfig(t, "http://127.0.0.1:1", "dead")) // a real kubeconfig whose server refuses connections
		if status, body := fetch(t, srv.URL+"/api/v1/topology"); status != http.StatusBadGateway || errorOf(t, body) == "" {
			t.Errorf("%d %s", status, body)
		}
	})

	t.Run("an unknown context names the choices", func(t *testing.T) {
		kc := fleet(t)
		srv := newAPI(t, kc)

		status, body := fetch(t, srv.URL+"/api/v1/topology?context=gamma")
		if status != http.StatusBadGateway || !strings.Contains(errorOf(t, body), "gamma") {
			t.Errorf("%d %s", status, body)
		}
	})
}

func TestTopology_StaysReadOnly(t *testing.T) {
	srv := serveCluster(t, routes())

	resp, err := http.Post(srv.URL+"/api/v1/topology", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("got %d", resp.StatusCode)
	}
}
