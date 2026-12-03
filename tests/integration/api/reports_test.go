package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/api"
	"github.com/markusewalker/kubedoctor/internal/reports"
	"github.com/markusewalker/kubedoctor/tests/testutil"
)

const reportsPath = "/api/v1/reports"

type invBody struct {
	ID, Title, Notes, CreatedAt, UpdatedAt string
	Diagnosis                              struct {
		ClusterName string
		Namespace   string
		Findings    []struct{ ID string }
		Summary     struct{ Total int }
	}
}

type invSummary struct {
	ID, Title, ClusterName, Namespace string
	Findings                          struct{ Total int }
}

// methods records the HTTP methods the fake cluster received, so a test can prove it was only read.
type methods struct {
	mu   sync.Mutex
	seen map[string]int
}

func (m *methods) add(method string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.seen == nil {
		m.seen = map[string]int{}
	}

	m.seen[method]++
}

func (m *methods) writes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	var out []string

	for method := range m.seen {
		if method != http.MethodGet && method != http.MethodHead {
			out = append(out, method)
		}
	}

	return out
}

type invServer struct {
	*httptest.Server
	cluster *methods
}

func newInvAPI(t *testing.T, tweak ...func(*api.Options)) invServer {
	t.Helper()

	store, err := reports.Open(filepath.Join(t.TempDir(), "kubedoctor.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	seen := &methods{}
	upstream := testutil.RouteServer(t, routes())
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.add(r.Method)
		upstream.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)

	kubeconfig := testutil.WriteKubeconfig(t, proxy.URL, "ctx")

	return invServer{
		Server: newAPI(t, kubeconfig, append([]func(*api.Options){func(o *api.Options) {
			o.Reports = store
			o.LoopbackOnly = true
		}}, tweak...)...),
		cluster: seen,
	}
}

func (s invServer) send(t *testing.T, method, path, body string, headers map[string]string) (int, []byte) {
	t.Helper()

	req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	out, _ := io.ReadAll(resp.Body)

	return resp.StatusCode, out
}

func (s invServer) create(t *testing.T, body string) invBody {
	t.Helper()

	status, out := s.send(t, "POST", reportsPath, body, nil)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, out)
	}

	var got invBody
	decode(t, out, &got)

	return got
}

func TestReports_CreateRunsTheDiagnosisOnTheServer(t *testing.T) {
	srv := newInvAPI(t)

	got := srv.create(t, `{}`)

	if len(got.ID) != 32 || got.Diagnosis.ClusterName != "ctx" || got.Diagnosis.Summary.Total == 0 || len(got.Diagnosis.Findings) != got.Diagnosis.Summary.Total {
		t.Fatalf("report was not produced from the cluster: %+v", got)
	}

	if !strings.Contains(got.Title, "ctx") {
		t.Errorf("default title should name the cluster: %q", got.Title)
	}
}

func TestReports_CreateUsesTheGivenTitleNotesAndNamespace(t *testing.T) {
	srv := newInvAPI(t)

	got := srv.create(t, `{"title":"Before upgrade","notes":"line 1\nline 2","namespace":"shop"}`)

	if got.Title != "Before upgrade" || got.Notes != "line 1\nline 2" || got.Diagnosis.Namespace != "shop" {
		t.Errorf("got %+v", got)
	}

	for _, f := range got.Diagnosis.Findings {
		if !strings.Contains(f.ID, "shop") {
			t.Errorf("finding %q is outside the requested namespace", f.ID)
		}
	}
}

func TestReports_CreateNeverWritesToTheCluster(t *testing.T) {
	srv := newInvAPI(t)

	id := srv.create(t, `{}`).ID
	srv.send(t, "PATCH", reportsPath+"/"+id, `{"notes":"x"}`, nil)
	srv.send(t, "DELETE", reportsPath+"/"+id, "", nil)

	if w := srv.cluster.writes(); len(w) != 0 {
		t.Errorf("the cluster received %v", w)
	}
}

func TestReports_ListGetUpdateDelete(t *testing.T) {
	srv := newInvAPI(t)

	status, out := srv.send(t, "GET", reportsPath, "", nil)

	var empty []invSummary
	decode(t, out, &empty)

	if status != 200 || empty == nil || len(empty) != 0 {
		t.Fatalf("empty list should be []: %d %s", status, out)
	}

	first := srv.create(t, `{"title":"first"}`)
	second := srv.create(t, `{"title":"second","namespace":"shop"}`)

	_, out = srv.send(t, "GET", reportsPath, "", nil)

	var list []invSummary
	decode(t, out, &list)

	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("list should be newest first: %+v", list)
	}

	if list[0].Namespace != "shop" || list[0].ClusterName != "ctx" || list[0].Findings.Total == 0 {
		t.Errorf("summary: %+v", list[0])
	}

	if strings.Contains(string(out), `"findings":[`) || strings.Contains(string(out), "rootCauses\":[") {
		t.Error("the list must not carry whole reports")
	}

	status, out = srv.send(t, "GET", reportsPath+"/"+first.ID, "", nil)

	var got invBody
	decode(t, out, &got)

	if status != 200 || got.Title != "first" || len(got.Diagnosis.Findings) == 0 {
		t.Fatalf("get: %d %s", status, out)
	}

	status, out = srv.send(t, "PATCH", reportsPath+"/"+first.ID, `{"title":"renamed","notes":"seen by on-call"}`, nil)

	decode(t, out, &got)

	if status != 200 || got.Title != "renamed" || got.Notes != "seen by on-call" || len(got.Diagnosis.Findings) == 0 {
		t.Fatalf("patch: %d %s", status, out)
	}

	if status, _ = srv.send(t, "DELETE", reportsPath+"/"+first.ID, "", nil); status != http.StatusNoContent {
		t.Errorf("delete: %d", status)
	}

	if status, _ = srv.send(t, "GET", reportsPath+"/"+first.ID, "", nil); status != http.StatusNotFound {
		t.Errorf("deleted report still readable: %d", status)
	}

	if status, _ = srv.send(t, "DELETE", reportsPath+"/"+first.ID, "", nil); status != http.StatusNotFound {
		t.Errorf("second delete: %d", status)
	}
}

func TestReports_UnknownAndMalformedIDsAre404(t *testing.T) {
	srv := newInvAPI(t)

	for _, id := range []string{"missing", strings.Repeat("a", 32), "%27%20OR%201=1", strings.Repeat("a", 500), "..%2F..%2Fetc"} {
		for _, method := range []string{"GET", "DELETE"} {
			if status, out := srv.send(t, method, reportsPath+"/"+id, "", nil); status != http.StatusNotFound {
				t.Errorf("%s %s: %d %s", method, id, status, out)
			}
		}

		if status, _ := srv.send(t, "PATCH", reportsPath+"/"+id, `{"notes":"x"}`, nil); status != http.StatusNotFound {
			t.Errorf("PATCH %s: %d", id, status)
		}
	}
}

func TestReports_BadRequests(t *testing.T) {
	srv := newInvAPI(t)
	id := srv.create(t, `{}`).ID

	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{"empty body without a content type", "POST", reportsPath, "", http.StatusUnsupportedMediaType},
		{"not json", "POST", reportsPath, "nope", http.StatusBadRequest},
		{"unknown field", "POST", reportsPath, `{"report":{"findings":[]}}`, http.StatusBadRequest},
		{"trailing data", "POST", reportsPath, `{} {}`, http.StatusBadRequest},
		{"title too long", "POST", reportsPath, `{"title":"` + strings.Repeat("x", 121) + `"}`, http.StatusBadRequest},
		{"bad namespace", "POST", reportsPath, `{"namespace":"Bad;NS"}`, http.StatusBadRequest},
		{"bad context", "POST", reportsPath, `{"context":"a\u0000b"}`, http.StatusBadRequest},
		{"unknown context", "POST", reportsPath, `{"context":"nope"}`, http.StatusBadGateway},
		{"patch with nothing", "PATCH", reportsPath + "/" + id, `{}`, http.StatusBadRequest},
		{"patch unknown field", "PATCH", reportsPath + "/" + id, `{"report":null}`, http.StatusBadRequest},
		{"patch blank title", "PATCH", reportsPath + "/" + id, `{"title":""}`, http.StatusBadRequest},
		{"too large", "POST", reportsPath, `{"notes":"` + strings.Repeat("x", 200000) + `"}`, http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := map[string]string{}
			if tt.body == "" {
				headers["Content-Type"] = "text/plain"
			}

			status, out := srv.send(t, tt.method, tt.path, tt.body, headers)
			if status != tt.want {
				t.Errorf("got %d, want %d: %s", status, tt.want, out)
			}
		})
	}
}

func TestReports_CreateWithBlankTitleFallsBackToTheDefault(t *testing.T) {
	got := newInvAPI(t).create(t, `{"title":"  "}`)

	if !strings.Contains(got.Title, "ctx") {
		t.Errorf("got %q", got.Title)
	}
}

// A page on another origin can make a browser send a request to localhost. These checks stop it.
func TestReports_WritesRefuseCrossSiteRequests(t *testing.T) {
	srv := newInvAPI(t)
	id := srv.create(t, `{}`).ID

	cross := []map[string]string{
		{"Origin": "https://evil.example"},
		{"Origin": "null"},
		{"Origin": "http://localhost:9999"},
		{"Sec-Fetch-Site": "cross-site"},
		{"Sec-Fetch-Site": "same-site"},
	}

	// The same host under a scheme that is not a web page must not pass either.
	cross = append(cross, map[string]string{"Origin": "ftp://" + strings.TrimPrefix(srv.URL, "http://")})

	for _, headers := range cross {
		for _, req := range []struct{ method, path, body string }{
			{"POST", reportsPath, `{}`},
			{"PATCH", reportsPath + "/" + id, `{"notes":"x"}`},
			{"DELETE", reportsPath + "/" + id, ""},
		} {
			if status, out := srv.send(t, req.method, req.path, req.body, headers); status != http.StatusForbidden {
				t.Errorf("%s with %v: %d %s", req.method, headers, status, out)
			}
		}
	}

	if status, _ := srv.send(t, "GET", reportsPath+"/"+id, "", nil); status != 200 {
		t.Errorf("the report must have survived the forged requests: %d", status)
	}
}

func TestReports_WritesAcceptSameOriginRequests(t *testing.T) {
	srv := newInvAPI(t)

	for _, headers := range []map[string]string{
		{"Origin": srv.URL, "Sec-Fetch-Site": "same-origin"},
		{"Sec-Fetch-Site": "none"},
		{},
	} {
		if status, out := srv.send(t, "POST", reportsPath, `{}`, headers); status != http.StatusCreated {
			t.Errorf("%v: %d %s", headers, status, out)
		}
	}
}

func TestReports_WritesNeedJSON(t *testing.T) {
	srv := newInvAPI(t)

	for _, contentType := range []string{"text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x", ""} {
		if status, out := srv.send(t, "POST", reportsPath, `{}`, map[string]string{"Content-Type": contentType}); status != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: %d %s", contentType, status, out)
		}
	}

	if status, out := srv.send(t, "POST", reportsPath, `{}`, map[string]string{"Content-Type": "application/json; charset=utf-8"}); status != http.StatusCreated {
		t.Errorf("a charset parameter is fine: %d %s", status, out)
	}
}

func TestReports_NoWritesWhenNotLoopbackOnly(t *testing.T) {
	srv := newInvAPI(t, func(o *api.Options) { o.LoopbackOnly = false })

	if status, out := srv.send(t, "POST", reportsPath, `{}`, nil); status != http.StatusForbidden || !strings.Contains(string(out), "loopback") {
		t.Errorf("%d %s", status, out)
	}

	if status, _ := srv.send(t, "GET", reportsPath, "", nil); status != 200 {
		t.Errorf("reading stays available: %d", status)
	}
}

func TestReports_NotConfigured(t *testing.T) {
	srv := newInvAPI(t, func(o *api.Options) { o.Reports = nil })

	for _, method := range []string{"GET", "POST"} {
		if status, _ := srv.send(t, method, reportsPath, `{}`, nil); status != http.StatusNotImplemented {
			t.Errorf("%s: %d", method, status)
		}
	}
}

func TestReports_OtherPathsAndMethodsStayReadOnly(t *testing.T) {
	srv := newInvAPI(t)
	id := srv.create(t, `{}`).ID

	for _, tt := range []struct{ method, path string }{
		{"POST", "/api/v1/diagnose"}, {"DELETE", "/api/v1/topology"}, {"PATCH", "/api/v1/cluster"}, {"POST", "/"},
		{"PUT", reportsPath}, {"PUT", reportsPath + "/" + id}, {"DELETE", reportsPath}, {"POST", reportsPath + "/" + id},
		{"POST", reportsPath + "/" + id + "/extra"}, {"POST", "/api/v1/reportsX"},
	} {
		if status, _ := srv.send(t, tt.method, tt.path, `{}`, nil); status != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: got %d, want 405", tt.method, tt.path, status)
		}
	}
}
