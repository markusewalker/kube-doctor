// Package output renders reports for the CLI.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/models"
)

type Options struct {
	Verbose bool
}

// FormatRef is a function that renders an object reference as "Kind namespace/name".
func FormatRef(ref models.ObjectRef) string {
	if ref.Namespace == "" {
		return ref.Kind + " " + ref.Name
	}

	return fmt.Sprintf("%s %s/%s", ref.Kind, ref.Namespace, ref.Name)
}

func WriteJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")

	return encoder.Encode(v)
}

// WriteDiagnosticReport is a function that renders a human-readable diagnostic report.
func WriteDiagnosticReport(w io.Writer, report models.DiagnosticReport, opts Options) {
	namespace := report.Namespace
	if namespace == "" {
		namespace = "all"
	}

	summary := report.Summary

	_, _ = fmt.Fprintln(w, "====================")
	_, _ = fmt.Fprintln(w, "Diagnostic Findings")
	_, _ = fmt.Fprintln(w, "====================")
	_, _ = fmt.Fprintf(w, "Cluster:    %s\n", report.ClusterName)
	_, _ = fmt.Fprintf(w, "Namespace:  %s\n", namespace)
	_, _ = fmt.Fprintf(w, "Findings:   %d (%d critical, %d high, %d medium, %d low, %d info)\n",
		summary.Total, summary.Critical, summary.High, summary.Medium, summary.Low, summary.Info)

	if len(report.Findings) == 0 {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintln(w, "No issues found.")

		return
	}

	if !opts.Verbose {
		writeConcise(w, report)

		return
	}

	causesByFinding := map[string][]models.RootCause{}

	for _, cause := range report.RootCauses {
		for _, id := range cause.FindingIDs {
			causesByFinding[id] = append(causesByFinding[id], cause)
		}
	}

	for _, finding := range report.Findings {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintf(w, "[%s] %s\n", strings.ToUpper(string(finding.Severity)), finding.Title)
		_, _ = fmt.Fprintf(w, "  Resource:  %s\n", FormatRef(finding.Resource))
		_, _ = fmt.Fprintf(w, "  Rule:      %s\n", finding.RuleID)
		_, _ = fmt.Fprintf(w, "  Detail:    %s\n", finding.Description)

		if len(finding.Evidence) > 0 {
			_, _ = fmt.Fprintln(w, "  Evidence:")

			for _, e := range finding.Evidence {
				_, _ = fmt.Fprintf(w, "    - %s\n", e)
			}
		}

		for _, c := range causesByFinding[finding.ID] {
			_, _ = fmt.Fprintf(w, "  Probable cause: %s [%s, %s confidence]\n", c.Summary, c.Kind, c.Confidence)
		}
	}

	if len(report.RootCauses) == 0 {
		return
	}

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "ROOT CAUSES")

	for _, cause := range report.RootCauses {
		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintf(w, "%s: %s\n", cause.Kind, cause.Summary)
		_, _ = fmt.Fprintf(w, "  Located at: %s\n", FormatRef(cause.Resource))

		if cause.Reason != "" {
			_, _ = fmt.Fprintf(w, "  Reason:     %s\n", cause.Reason)
		}

		_, _ = fmt.Fprintf(w, "  Confidence: %s (%s)\n", cause.Confidence, cause.ConfidenceReason)
		_, _ = fmt.Fprintf(w, "  Explains:   %d finding(s)\n", len(cause.FindingIDs))

		for _, id := range cause.FindingIDs {
			_, _ = fmt.Fprintf(w, "    * %s\n", id)
		}

		_, _ = fmt.Fprintln(w, "  Evidence:")

		for _, e := range cause.Evidence {
			_, _ = fmt.Fprintf(w, "    - %s\n", e)
		}

		if len(cause.Remediations) == 0 {
			continue
		}

		_, _ = fmt.Fprintln(w, "  Recommended steps:")

		for i, r := range cause.Remediations {
			_, _ = fmt.Fprintf(w, "    %d. %s\n", i+1, r.Title)

			if r.Description != "" {
				_, _ = fmt.Fprintf(w, "       %s\n", r.Description)
			}

			for _, cmd := range r.Commands {
				_, _ = fmt.Fprintf(w, "       $ %s\n", cmd)
			}
		}
	}
}
