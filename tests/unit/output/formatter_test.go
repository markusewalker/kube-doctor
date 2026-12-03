package output_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/output"
)

func TestFormatRef(t *testing.T) {
	if got := output.FormatRef(models.ObjectRef{Kind: "Pod", Namespace: "ns", Name: "p"}); got != "Pod ns/p" {
		t.Errorf("got %q", got)
	}
	if got := output.FormatRef(models.ObjectRef{Kind: "Node", Name: "n1"}); got != "Node n1" {
		t.Errorf("got %q", got)
	}
}

func TestWriteDiagnosticReport(t *testing.T) {
	report := diagnostics.NewReport("my-ctx", "prod", []models.Finding{{
		RuleID:      "pod-crashloop",
		Severity:    models.SeverityCritical,
		Title:       "Pod is in CrashLoopBackOff",
		Description: "1 of 1 containers crashing", Resource: models.ObjectRef{Kind: "Pod", Namespace: "prod", Name: "api"},
		Evidence: []string{"container \"app\" OOMKilled"},
		ID:       "pod-crashloop:Pod/prod/api",
	}}, []models.RootCause{{
		ID: "OOMKilled:Pod/prod/api", Kind: models.CauseOOMKilled, Summary: "Pod prod/api exceeds its memory limit",
		Confidence: models.ConfidenceHigh, ConfidenceReason: "last termination reason is OOMKilled",
		Resource: models.ObjectRef{Kind: "Pod", Namespace: "prod", Name: "api"}, FindingIDs: []string{"pod-crashloop:Pod/prod/api"},
		Evidence: []string{"last termination: OOMKilled (exit code 137)"},
	}})

	var buf bytes.Buffer
	output.WriteDiagnosticReport(&buf, report, output.Options{Verbose: true})
	out := buf.String()

	for _, want := range []string{
		"Cluster:    my-ctx", "Namespace:  prod", "1 (1 critical, 0 high",
		"[CRITICAL] Pod is in CrashLoopBackOff", "Pod prod/api", "pod-crashloop",
		"1 of 1 containers crashing", "- container \"app\" OOMKilled",
		"Probable cause: Pod prod/api exceeds its memory limit [OOMKilled, high confidence]", "ROOT CAUSES", "Located at: Pod prod/api",
		"Confidence: high (last termination reason is OOMKilled)",
		"Explains:   1 finding(s)", "* pod-crashloop:Pod/prod/api", "- last termination: OOMKilled (exit code 137)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestWriteDiagnosticReport_NoFindingsAndAllNamespaces(t *testing.T) {
	var buf bytes.Buffer

	output.WriteDiagnosticReport(&buf, diagnostics.NewReport("c", "", nil, nil), output.Options{})
	if out := buf.String(); !strings.Contains(out, "Namespace:  all") || !strings.Contains(out, "No issues found.") {
		t.Errorf("got:\n%s", out)
	}
}

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	var got map[string]any

	if err := output.WriteJSON(&buf, diagnostics.NewReport("c", "", nil, nil)); err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if f, ok := got["findings"].([]any); !ok || len(f) != 0 {
		t.Errorf("findings should be an empty array, got %#v", got["findings"])
	}
}
