package api

import (
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// reportsPath is the one part of the API that can change anything, and it only changes
// KubeDoctor's own store, never the cluster.
const reportsPath = "/api/v1/reports"

func isReportPath(p string) bool {
	return p == reportsPath || strings.HasPrefix(p, reportsPath+"/")
}

// guardWrites is a function that lets GET and HEAD through everywhere and rejects every other method,
// except that reports may be created, edited and deleted. Those writes are held to a stricter
// standard because a web page on another origin can make a browser send requests to localhost:
//   - only when listening on a loopback address;
//   - only from the same origin (Sec-Fetch-Site and Origin are checked when the browser sends them);
//   - only with a JSON body, which a cross-origin page cannot send without a CORS preflight, and this
//     server never answers preflights.
func guardWrites(next http.Handler, loopbackOnly bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)

			return
		}

		writable := r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodDelete

		if !writable || !isReportPath(r.URL.Path) {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method not allowed: the API is read-only")

			return
		}

		if !loopbackOnly {
			writeError(w, http.StatusForbidden, "reports can only be changed when listening on a loopback address")

			return
		}

		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross-origin requests are not allowed")

			return
		}

		if r.Method != http.MethodDelete && !isJSON(r) {
			writeError(w, http.StatusUnsupportedMediaType, "send the body as application/json")

			return
		}

		next.ServeHTTP(w, r)
	})
}

// sameOrigin reports whether a request came from this server's own pages. Requests without browser
// headers (curl, scripts) are allowed: they are not a cross-site attack, which needs a browser.
func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}

	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}

	return strings.EqualFold(parsed.Host, r.Host)
}

func isJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

	return err == nil && mediaType == "application/json"
}

// loopbackHost is a function that only accepts requests addressed to a loopback host name.
func loopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}

		host = strings.Trim(strings.ToLower(host), "[]")

		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			writeError(w, http.StatusForbidden, "forbidden host")

			return
		}

		next.ServeHTTP(w, r)
	})
}

// secureHeaders is a function that stops browsers and proxies from caching or sniffing API responses.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logRequests is a function that logs the method, path, status and duration of each request. It
// logs the path only, never the query string.
func logRequests(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		logger.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}
