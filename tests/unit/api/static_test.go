package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/markusewalker/kubedoctor/internal/api"
)

var ui = fstest.MapFS{
	"index.html":            {Data: []byte("<!doctype html><title>KubeDoctor</title>")},
	"theme-init.js":         {Data: []byte("document.documentElement.dataset.theme='light'")},
	"favicon.svg":           {Data: []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")},
	"assets/app-3f9a1c.js":  {Data: []byte("console.log('app')")},
	"assets/app-77be02.css": {Data: []byte("body{margin:0}")},
}

func handlerWithUI(loopbackOnly bool) http.Handler {
	return api.NewHandler(api.Options{ClientFor: noClient, UI: ui, LoopbackOnly: loopbackOnly})
}

func serve(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func fetchURL(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func TestStatic_ServesTheIndexAtTheRoot(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	resp, body := fetchURL(t, srv.URL+"/")
	if resp.StatusCode != 200 || !strings.Contains(body, "<title>KubeDoctor</title>") {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Errorf("Content-Type = %q", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("index.html must be revalidated, Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
}

func TestStatic_ContentSecurityPolicyAndHeaders(t *testing.T) {
	srv := serve(t, handlerWithUI(false))
	resp, _ := fetchURL(t, srv.URL+"/")

	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "connect-src 'self'", "object-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP missing %q: %s", want, csp)
		}
	}

	// Scripts may only come from this server: no inline scripts, no eval, no remote origins.
	for _, forbidden := range []string{"unsafe-eval", "script-src", "http://", "https://", "*"} {
		if strings.Contains(csp, forbidden) {
			t.Errorf("CSP must not contain %q: %s", forbidden, csp)
		}
	}
	// Inline styles are allowed on elements only (the meters set a width), never as style blocks.
	if strings.Contains(csp, "style-src 'self' 'unsafe-inline'") || !strings.Contains(csp, "style-src-attr 'unsafe-inline'") {
		t.Errorf("inline styles should be limited to attributes: %s", csp)
	}

	if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Referrer-Policy") != "no-referrer" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("security headers: %v", resp.Header)
	}
}

func TestStatic_HashedAssetsAreCachedForever(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	js, body := fetchURL(t, srv.URL+"/assets/app-3f9a1c.js")
	if js.StatusCode != 200 || body != "console.log('app')" {
		t.Fatalf("%d %q", js.StatusCode, body)
	}
	if !strings.Contains(js.Header.Get("Content-Type"), "javascript") {
		t.Errorf("js Content-Type = %q", js.Header.Get("Content-Type"))
	}
	if got := js.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("asset Cache-Control = %q", got)
	}

	css, _ := fetchURL(t, srv.URL+"/assets/app-77be02.css")
	if !strings.HasPrefix(css.Header.Get("Content-Type"), "text/css") {
		t.Errorf("css Content-Type = %q", css.Header.Get("Content-Type"))
	}
}

func TestStatic_UnhashedFilesAreRevalidated(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	for _, path := range []string{"/theme-init.js", "/favicon.svg"} {
		resp, _ := fetchURL(t, srv.URL+path)
		if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d, Cache-Control %q", path, resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	}
}

func TestStatic_ClientRoutesFallBackToTheIndex(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	for _, path := range []string{"/findings", "/clusters/prod", "/a/b/c", "/assets/"} {
		resp, body := fetchURL(t, srv.URL+path)
		if resp.StatusCode != 200 || !strings.Contains(body, "KubeDoctor") {
			t.Errorf("%s: %d %q", path, resp.StatusCode, body)
		}
	}
}

func TestStatic_MissingAssetsAre404NotHTML(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	for _, path := range []string{"/assets/gone-123.js", "/missing.css", "/robots.txt"} {
		resp, body := fetchURL(t, srv.URL+path)
		if resp.StatusCode != 404 || strings.Contains(body, "<title>") || !strings.Contains(body, `"error"`) {
			t.Errorf("%s: %d %q (a broken asset link must not be answered with the page)", path, resp.StatusCode, body)
		}
	}
}

func TestStatic_UnknownAPIPathsStayJSON404(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	for _, path := range []string{"/api", "/api/", "/api/v1/nope", "/api/v2/health"} {
		resp, body := fetchURL(t, srv.URL+path)
		if resp.StatusCode != 404 || strings.Contains(body, "<title>") || !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: %d %q (%s)", path, resp.StatusCode, body, resp.Header.Get("Content-Type"))
		}
	}
}

func TestStatic_APIRoutesTakePrecedenceOverTheUI(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	resp, body := fetchURL(t, srv.URL+"/healthz")
	if resp.StatusCode != 200 || !strings.Contains(body, `"ok"`) {
		t.Errorf("%d %q", resp.StatusCode, body)
	}
}

func TestStatic_TraversalCannotEscapeTheUI(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	for _, path := range []string{"/../../etc/passwd", "/%2e%2e/%2e%2e/etc/passwd", "/assets/../../go.mod", "/..%2f..%2fetc%2fpasswd", "//etc/passwd", "/.%00./x"} {
		resp, body := fetchURL(t, srv.URL+path)

		if strings.Contains(body, "root:") || strings.Contains(body, "module ") {
			t.Errorf("%s leaked a file: %q", path, body)
		}
		if resp.StatusCode >= 500 {
			t.Errorf("%s: server error %d", path, resp.StatusCode)
		}
	}
}

func TestStatic_IndexHTMLRedirectsToTheRoot(t *testing.T) {
	srv := serve(t, handlerWithUI(false))

	resp, body := fetchURL(t, srv.URL+"/index.html") // net/http redirects /index.html to ./
	if resp.StatusCode != 200 || !strings.Contains(body, "KubeDoctor") || resp.Request.URL.Path != "/" {
		t.Errorf("%d %s %q", resp.StatusCode, resp.Request.URL.Path, body)
	}
}

func TestStatic_WithoutAUIOnlyTheAPIIsServed(t *testing.T) {
	srv := serve(t, api.NewHandler(api.Options{ClientFor: noClient}))

	for _, path := range []string{"/", "/findings", "/assets/app.js"} {
		resp, body := fetchURL(t, srv.URL+path)
		if resp.StatusCode != 404 || !strings.Contains(body, `"error"`) || resp.Header.Get("Content-Security-Policy") != "" {
			t.Errorf("%s: %d %q", path, resp.StatusCode, body)
		}
	}
}

func TestStatic_StaysReadOnlyAndHostGuarded(t *testing.T) {
	h := handlerWithUI(true)

	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		r := httptest.NewRequest(method, "/", strings.NewReader("x"))
		r.Host = "localhost"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /: %d", method, w.Code)
		}
	}

	// The UI is protected from DNS rebinding exactly like the API.
	for _, path := range []string{"/", "/assets/app-3f9a1c.js", "/findings"} {
		if w := get(h, "evil.example.com", path); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "KubeDoctor") {
			t.Errorf("%s with a foreign Host: %d %q", path, w.Code, w.Body.String())
		}
	}
	if w := get(h, "localhost:8080", "/"); w.Code != http.StatusOK {
		t.Errorf("localhost should be allowed: %d", w.Code)
	}
}
