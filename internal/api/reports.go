package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/reports"
	"github.com/markusewalker/kubedoctor/internal/service"
)

const maxBodyBytes = 64 << 10

var reportIDRE = regexp.MustCompile(`^[0-9a-f]{32}$`)

type createReportRequest struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Notes     string `json:"notes"`
	Title     string `json:"title"`
}

type updateReportRequest struct {
	Notes *string `json:"notes"`
	Title *string `json:"title"`
}

// store is a helper function that returns the report store, or answers 501 when there is none.
func (s *server) store(w http.ResponseWriter) (reports.Store, bool) {
	if s.reports == nil {
		writeError(w, http.StatusNotImplemented, "report storage is not configured")

		return nil, false
	}

	return s.reports, true
}

// listReports is a helper function that handles GET /api/v1/reports, newest first.
func (s *server) listReports(w http.ResponseWriter, r *http.Request) {
	store, ok := s.store(w)
	if !ok {
		return
	}

	if _, ok := parseQuery(w, r); !ok {
		return
	}

	list, err := store.List(r.Context())
	if err != nil {
		writeStoreError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, list)
}

// createReport is a helper function that handles POST /api/v1/reports. The server runs the
// diagnosis itself, so what is saved is always something KubeDoctor observed, never something a client sent.
func (s *server) createReport(w http.ResponseWriter, r *http.Request) {
	store, ok := s.store(w)
	if !ok {
		return
	}

	var request createReportRequest
	if !readBody(w, r, &request) {
		return
	}

	if request.Namespace != "" && !namespaceRE.MatchString(request.Namespace) {
		writeError(w, http.StatusBadRequest, "invalid namespace")

		return
	}

	client, ok := s.clientNamed(w, request.Context)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout.ThirtySecondTimeout)
	defer cancel()

	result, err := service.Diagnose(ctx, client.Clientset, client.Context, service.DiagnoseOptions{Namespace: request.Namespace})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())

		return
	}

	title := strings.TrimSpace(request.Title)
	if title == "" {
		title = fmt.Sprintf("%s · %s", result.Report.ClusterName, time.Now().UTC().Format("2006-01-02 15:04:05 UTC"))
	}

	saved, err := store.Create(r.Context(), reports.Report{Notes: request.Notes, Diagnosis: result.Report, Title: title})
	if err != nil {
		writeStoreError(w, err)

		return
	}

	w.Header().Set("Location", reportsPath+"/"+saved.ID)
	writeJSON(w, http.StatusCreated, saved)
}

// getReport is a helper function that handles GET /api/v1/reports/{id}.
func (s *server) getReport(w http.ResponseWriter, r *http.Request) {
	store, ok := s.store(w)
	if !ok {
		return
	}

	id, ok := reportID(w, r)
	if !ok {
		return
	}

	got, err := store.Get(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, got)
}

// updateReport is a helper function that handles PATCH /api/v1/reports/{id}. Only the title
// and notes can change; the saved report is the evidence and stays as it was.
func (s *server) updateReport(w http.ResponseWriter, r *http.Request) {
	store, ok := s.store(w)
	if !ok {
		return
	}

	id, ok := reportID(w, r)
	if !ok {
		return
	}

	var request updateReportRequest
	if !readBody(w, r, &request) {
		return
	}

	updated, err := store.Update(r.Context(), id, reports.Update{Notes: request.Notes, Title: request.Title})
	if err != nil {
		writeStoreError(w, err)

		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// deleteReport is a helper function that handles DELETE /api/v1/reports/{id}.
func (s *server) deleteReport(w http.ResponseWriter, r *http.Request) {
	store, ok := s.store(w)
	if !ok {
		return
	}

	id, ok := reportID(w, r)
	if !ok {
		return
	}

	if err := store.Delete(r.Context(), id); err != nil {
		writeStoreError(w, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// reportID is a helper function that reads the id from the path. Anything that is not a well-formed
// id cannot exist, so it is a 404 without touching the store.
func reportID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !reportIDRE.MatchString(id) {
		writeError(w, http.StatusNotFound, reports.ErrNotFound.Error())

		return "", false
	}

	return id, true
}

// readBody is a helper function that decodes exactly one JSON object, rejecting unknown fields, trailing
// data and anything over maxBodyBytes.
func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(into)
	if err == nil {
		if _, extra := decoder.Token(); !errors.Is(extra, io.EOF) {
			err = errors.New("unexpected data after the JSON object")
		}
	}

	if err == nil {
		return true
	}

	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "the request body is too large")

		return false
	}

	writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())

	return false
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, reports.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, reports.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		// The underlying error can name a file path, so it is not sent to the client.
		writeError(w, http.StatusInternalServerError, "could not access report storage")
	}
}
