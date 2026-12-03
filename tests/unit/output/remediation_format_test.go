package output_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/output"
)

func TestWriteDiagnosticReport_Remediations(t *testing.T) {
	cause := models.RootCause{
		ID: "ImagePullFailure:Pod/shop/web-1", Kind: models.CauseImagePullFailure, Summary: "cannot pull",
		Confidence: models.ConfidenceHigh, ConfidenceReason: "events agree", FindingIDs: []string{"f1"},
		Resource: models.ObjectRef{Kind: "Pod", Namespace: "shop", Name: "web-1"},
		Remediations: []models.Remediation{
			{Title: "Check the image reference", Description: "Confirm the image name.",
				Commands: []models.Command{{Verb: "describe", Resource: "pod", Name: "web-1", Namespace: "shop"}}},
			{Title: "Advice only", Description: "Looks like a typo."},
		},
	}
	report := diagnostics.NewReport("c", "", []models.Finding{{ID: "f1", Severity: models.SeverityHigh}}, []models.RootCause{cause})

	var buf bytes.Buffer
	output.WriteDiagnosticReport(&buf, report, output.Options{Verbose: true})
	out := buf.String()

	for _, want := range []string{
		"Recommended steps:",
		"1. Check the image reference", "Confirm the image name.", "$ kubectl describe pod web-1 -n shop",
		"2. Advice only", "Looks like a typo.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "$ kubectl") != 1 {
		t.Errorf("text-only remediation must not print a command:\n%s", out)
	}
}

func TestWriteDiagnosticReport_NoRemediationsOmitsSection(t *testing.T) {
	cause := models.RootCause{ID: "x", Kind: models.CauseOOMKilled, FindingIDs: []string{"f1"}}
	report := diagnostics.NewReport("c", "", []models.Finding{{ID: "f1"}}, []models.RootCause{cause})

	var buf bytes.Buffer
	output.WriteDiagnosticReport(&buf, report, output.Options{Verbose: true})
	if strings.Contains(buf.String(), "Recommended steps:") {
		t.Errorf("got:\n%s", buf.String())
	}
}
