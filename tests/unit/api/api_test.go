package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/markusewalker/kubedoctor/internal/api"
	"github.com/markusewalker/kubedoctor/internal/cluster"
)

func TestIsLoopbackAddress(t *testing.T) {
	loopback := []string{"127.0.0.1:8080", "localhost:8080", "LOCALHOST:1", "[::1]:8080", "127.5.5.5:80"}
	for _, a := range loopback {
		if !api.IsLoopbackAddress(a) {
			t.Errorf("%q should be loopback", a)
		}
	}

	exposed := []string{":8080", "0.0.0.0:8080", "[::]:8080", "192.168.1.5:8080", "example.com:80", "10.0.0.1:1", "nonsense", ""}
	for _, a := range exposed {
		if api.IsLoopbackAddress(a) {
			t.Errorf("%q must not count as loopback", a)
		}
	}
}

func noClient(string) (*cluster.Client, error) { return nil, io.EOF }

func get(h http.Handler, host, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// DNS rebinding: a hostile page resolves its own name to 127.0.0.1, so the Host header is the only tell.
func TestLoopbackHostGuard(t *testing.T) {
	guarded := api.NewHandler(api.Options{ClientFor: noClient, LoopbackOnly: true})

	for _, host := range []string{"localhost:8080", "localhost", "127.0.0.1:9", "127.0.0.1", "[::1]:8080", "LocalHost:80"} {
		if w := get(guarded, host, "/healthz"); w.Code != http.StatusOK {
			t.Errorf("Host %q should be allowed, got %d", host, w.Code)
		}
	}

	for _, host := range []string{"evil.example.com", "evil.example.com:8080", "localhost.evil.com", "127.0.0.1.evil.com", "192.168.1.5:8080", "", "0.0.0.0:80"} {
		w := get(guarded, host, "/healthz")
		if w.Code != http.StatusForbidden {
			t.Errorf("Host %q must be rejected, got %d", host, w.Code)
		}
		if !strings.Contains(w.Body.String(), "forbidden host") {
			t.Errorf("Host %q: body %q", host, w.Body.String())
		}
	}

	open := api.NewHandler(api.Options{ClientFor: noClient, LoopbackOnly: false})
	if w := get(open, "kubedoctor.internal:8080", "/healthz"); w.Code != http.StatusOK {
		t.Errorf("without LoopbackOnly any host is allowed, got %d", w.Code)
	}
}

func TestReadOnlyEnforcedForEveryMethodAndPath(t *testing.T) {
	h := api.NewHandler(api.Options{ClientFor: noClient})

	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "CONNECT", "FOO"} {
		for _, path := range []string{"/healthz", "/api/v1/diagnose", "/api/v1/cluster", "/api/v1/health", "/nonexistent", "/"} {
			r := httptest.NewRequest(method, path, strings.NewReader("{}"))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: got %d, want 405", method, path, w.Code)
			}
			if w.Header().Get("Allow") != "GET, HEAD" {
				t.Errorf("%s %s: Allow = %q", method, path, w.Header().Get("Allow"))
			}
		}
	}
}

func TestHeadAndNotFoundAndSecurityHeaders(t *testing.T) {
	h := api.NewHandler(api.Options{ClientFor: noClient})

	// Use a real server: ResponseRecorder does not strip HEAD bodies the way net/http does.
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Head(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(body) != 0 {
		t.Errorf("HEAD: %d, body %q", resp.StatusCode, body)
	}

	w := get(h, "localhost", "/api/v1/nope")
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"error"`) {
		t.Errorf("404: %d %q", w.Code, w.Body.String())
	}

	for name, want := range map[string]string{
		"Content-Type":           "application/json; charset=utf-8",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
	} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestRequestLoggingOmitsQueryString(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{ClientFor: noClient, Logger: newLogger(&buf)})

	get(h, "localhost", "/api/v1/diagnose?namespace=Bad_NS&context=secret-context")
	get(h, "localhost", "/healthz")

	out := buf.String()
	if !regexp.MustCompile(`GET /api/v1/diagnose 400 `).MatchString(out) || !strings.Contains(out, "GET /healthz 200 ") {
		t.Errorf("log: %q", out)
	}
	if strings.Contains(out, "secret-context") || strings.Contains(out, "Bad_NS") || strings.Contains(out, "?") {
		t.Errorf("query string leaked into the log: %q", out)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func TestServe_StartsAnswersAndShutsDownGracefully(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	announce := &syncBuffer{}
	done := make(chan error, 1)

	go func() {
		done <- api.Serve(ctx, "127.0.0.1:0", api.NewHandler(api.Options{ClientFor: noClient, LoopbackOnly: true}), announce)
	}()

	var url string

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if m := regexp.MustCompile(`http://(\S+)`).FindStringSubmatch(announce.String()); m != nil {
			url = "http://" + m[1]
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if url == "" {
		t.Fatalf("server never announced its address: %q", announce.String())
	}

	resp, err := http.Get(url + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"ok"`) {
		t.Errorf("healthz: %d %s", resp.StatusCode, body)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("clean shutdown should return nil, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after cancellation")
	}

	if _, err := http.Get(url + "/healthz"); err == nil {
		t.Error("server should be closed after shutdown")
	}
}

func TestServe_ListenErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := api.Serve(ctx, "not-an-address", http.NewServeMux(), io.Discard); err == nil {
		t.Error("expected an error for a malformed address")
	}

	// A port already in use must be reported, not swallowed.
	first := &syncBuffer{}
	go api.Serve(ctx, "127.0.0.1:0", http.NewServeMux(), first) //nolint:errcheck

	var addr string
	for i := 0; i < 300 && addr == ""; i++ {
		if m := regexp.MustCompile(`http://(\S+)`).FindStringSubmatch(first.String()); m != nil {
			addr = m[1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	if addr == "" {
		t.Fatal("first server did not start")
	}
	if err := api.Serve(ctx, addr, http.NewServeMux(), io.Discard); err == nil {
		t.Error("expected an error for a port already in use")
	}
}
