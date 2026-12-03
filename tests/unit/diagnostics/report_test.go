package diagnostics_test

import (
	"errors"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cli"
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

func severityLevel(ss ...models.Severity) []models.Finding {
	var out []models.Finding

	for _, s := range ss {
		out = append(out, models.Finding{Severity: s})
	}

	return out
}

func TestParseSeverity(t *testing.T) {
	for in, want := range map[string]models.Severity{
		"critical": models.SeverityCritical,
		"HIGH":     models.SeverityHigh,
		" Medium ": models.SeverityMedium,
		"low":      models.SeverityLow,
		"info":     models.SeverityInfo,
	} {
		if got, err := models.ParseSeverity(in); err != nil || got != want {
			t.Errorf("ParseSeverity(%q) = %q, %v", in, got, err)
		}
	}

	for _, bad := range []string{"", "urgent", "warning"} {
		if _, err := models.ParseSeverity(bad); err == nil {
			t.Errorf("ParseSeverity(%q) should fail", bad)
		}
	}
}

func TestFilterBySeverity(t *testing.T) {
	in := severityLevel(models.SeverityCritical, models.SeverityMedium, models.SeverityInfo, models.SeverityHigh)
	got := diagnostics.FilterBySeverity(in, models.SeverityHigh)

	if len(got) != 2 || got[0].Severity != models.SeverityCritical || got[1].Severity != models.SeverityHigh {
		t.Errorf("got %+v", got)
	}

	if got := diagnostics.FilterBySeverity(in, models.SeverityInfo); len(got) != 4 {
		t.Errorf("info keeps everything, got %d", len(got))
	}

	if got := diagnostics.FilterBySeverity(nil, models.SeverityInfo); got == nil || len(got) != 0 {
		t.Errorf("result must be non-nil and empty, got %#v", got)
	}
}

func TestHasAtOrAbove(t *testing.T) {
	in := severityLevel(models.SeverityMedium, models.SeverityLow)
	if !diagnostics.HasAtOrAbove(in, models.SeverityMedium) || !diagnostics.HasAtOrAbove(in, models.SeverityInfo) {
		t.Error("expected true")
	}

	if diagnostics.HasAtOrAbove(in, models.SeverityHigh) || diagnostics.HasAtOrAbove(nil, models.SeverityInfo) {
		t.Error("expected false")
	}
}

func TestNewReport(t *testing.T) {
	r := diagnostics.NewReport("c", "ns", severityLevel(models.SeverityCritical, models.SeverityCritical, models.SeverityHigh, models.SeverityMedium, models.SeverityLow, models.SeverityInfo), nil)
	want := models.FindingSummary{Critical: 2, High: 1, Medium: 1, Low: 1, Info: 1, Total: 6}

	if r.Summary != want || r.ClusterName != "c" || r.Namespace != "ns" {
		t.Errorf("got %+v", r)
	}

	if empty := diagnostics.NewReport("c", "", nil, nil); empty.Findings == nil || empty.RootCauses == nil || empty.Summary.Total != 0 {
		t.Errorf("nil findings must become an empty slice: %+v", empty)
	}
}

func TestExitCode(t *testing.T) {
	if cli.ExitCode(nil) != 0 || cli.ExitCode(errors.New("x")) != 1 {
		t.Error("nil should be 0 and generic errors 1")
	}

	if got := cli.ExitCode(&cli.ExitError{Code: cli.ExitCodeFindings}); got != 2 {
		t.Errorf("got %d", got)
	}

	wrapped := errors.Join(errors.New("ctx"), &cli.ExitError{Code: 7})
	if cli.ExitCode(wrapped) != 7 {
		t.Error("wrapped ExitError should be found")
	}
}
