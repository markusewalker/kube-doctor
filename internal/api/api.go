package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/reports"
	"github.com/markusewalker/kubedoctor/internal/service"
	"github.com/markusewalker/kubedoctor/internal/topology"
)

const (
	maxContextLength = 253
)

type ClientFactory func(contextName string) (*cluster.Client, error)

type Options struct {
	ClientFor    ClientFactory
	Contexts     func() (models.ContextList, error)
	Reports      reports.Store
	Logger       *log.Logger
	LoopbackOnly bool
	UI           fs.FS
}

var namespaceRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

type server struct {
	clientFor    ClientFactory
	reports      reports.Store
	listContexts func() (models.ContextList, error)
	ui           fs.FS
}

// NewHandler is a function that returns the API handler. The cluster is only ever read. The one thing
// that can change is KubeDoctor's own report store, and only through the report routes:
// every other path rejects any method other than GET and HEAD before routing.
func NewHandler(opts Options) http.Handler {
	s := &server{clientFor: opts.ClientFor, reports: opts.Reports, listContexts: opts.Contexts, ui: opts.UI}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/v1/contexts", s.contexts)
	mux.HandleFunc("GET /api/v1/cluster", s.cluster)
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/diagnose", s.diagnose)
	mux.HandleFunc("GET /api/v1/topology", s.topology)
	mux.HandleFunc("GET /api/v1/reports", s.listReports)
	mux.HandleFunc("POST /api/v1/reports", s.createReport)
	mux.HandleFunc("GET /api/v1/reports/{id}", s.getReport)
	mux.HandleFunc("PATCH /api/v1/reports/{id}", s.updateReport)
	mux.HandleFunc("DELETE /api/v1/reports/{id}", s.deleteReport)
	mux.HandleFunc("GET /", s.static)

	var handler http.Handler = mux

	// The below helper functions are to help mitigate security risks by enforcing read-only access
	// (except for reports), restricting to loopback hosts if configured and adding secure headers.
	handler = guardWrites(handler, opts.LoopbackOnly)
	if opts.LoopbackOnly {
		handler = loopbackHost(handler)
	}

	handler = secureHeaders(handler)

	if opts.Logger != nil {
		handler = logRequests(opts.Logger, handler)
	}

	return handler
}

// healthz is a helper function that handles the /healthz endpoint. It returns a simple "ok" status.
func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// contexts is a helper function that handles the /api/v1/contexts endpoint. It lists the kubeconfig's contexts.
func (s *server) contexts(w http.ResponseWriter, r *http.Request) {
	if _, ok := parseQuery(w, r); !ok {
		return
	}

	if s.listContexts == nil {
		writeError(w, http.StatusNotImplemented, "listing contexts is not configured")

		return
	}

	list, err := s.listContexts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())

		return
	}

	writeJSON(w, http.StatusOK, list)
}

// cluster is a helper function that handles the /api/v1/cluster endpoint. It returns metadata about the cluster.
func (s *server) cluster(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}

	client, ok := s.client(w, query)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout.TenSecondTimeout)
	defer cancel()

	info, err := client.Discover(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return
	}

	if info.Nodes == nil {
		info.Nodes = []models.NodeMetadata{}
	}

	writeJSON(w, http.StatusOK, info)
}

// health is a helper function that handles the /api/v1/health endpoint. It returns the health report of the cluster.
func (s *server) health(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}

	client, ok := s.client(w, query)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout.ThirtySecondTimeout)
	defer cancel()

	report, err := service.Health(ctx, client.Clientset, client.Context)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return
	}

	writeJSON(w, http.StatusOK, report)
}

// topology is a helper function that handles the /api/v1/topology endpoint. It returns the graph of how
// resources relate.
func (s *server) topology(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}

	namespace := query.Get("namespace")
	if namespace != "" && !namespaceRE.MatchString(namespace) {
		writeError(w, http.StatusBadRequest, "invalid namespace")

		return
	}

	view := query.Get("view")
	if view != "" && view != topology.ViewFindings && view != topology.ViewAll {
		writeError(w, http.StatusBadRequest, "invalid view: use findings or all")

		return
	}

	client, ok := s.client(w, query)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout.ThirtySecondTimeout)
	defer cancel()

	graph, err := service.Topology(ctx, client.Clientset, client.Context, service.TopologyOptions{
		Namespace: namespace,
		View:      view,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return
	}

	writeJSON(w, http.StatusOK, graph)
}

// diagnose is a helper function that handles the /api/v1/diagnose endpoint. It returns the diagnosis report
// of the cluster.
func (s *server) diagnose(w http.ResponseWriter, r *http.Request) {
	query, ok := parseQuery(w, r)
	if !ok {
		return
	}

	namespace := query.Get("namespace")
	if namespace != "" && !namespaceRE.MatchString(namespace) {
		writeError(w, http.StatusBadRequest, "invalid namespace")

		return
	}

	var minSeverity models.Severity

	if raw := query.Get("minSeverity"); raw != "" {
		parsed, err := models.ParseSeverity(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())

			return
		}

		minSeverity = parsed
	}

	client, ok := s.client(w, query)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout.ThirtySecondTimeout)
	defer cancel()

	result, err := service.Diagnose(ctx, client.Clientset, client.Context, service.DiagnoseOptions{
		MinSeverity: minSeverity,
		Namespace:   namespace,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return
	}

	writeJSON(w, http.StatusOK, result.Report)
}

// parseQuery is a helper function that parses the query string from the request URL.
func parseQuery(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid query string")

		return nil, false
	}

	return query, true
}

// client is a helper function that retrieves a Kubernetes client for the given context from the query string.
func (s *server) client(w http.ResponseWriter, query url.Values) (*cluster.Client, bool) {
	return s.clientNamed(w, query.Get("context"))
}

// clientNamed is a helper function that retrieves a Kubernetes client for the named context ("" for the default).
func (s *server) clientNamed(w http.ResponseWriter, contextName string) (*cluster.Client, bool) {
	if len(contextName) > maxContextLength || strings.ContainsFunc(contextName, isControl) {
		writeError(w, http.StatusBadRequest, "invalid context")

		return nil, false
	}

	client, err := s.clientFor(contextName)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return nil, false
	}

	return client, true
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

// IsLoopbackAddress is a function that checks if the given address is a loopback address.
func IsLoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return false
	}

	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
