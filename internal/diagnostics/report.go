package diagnostics

import "github.com/markusewalker/kubedoctor/internal/models"

// FilterBySeverity returns the findings at or above min, preserving order.
func FilterBySeverity(findings []models.Finding, min models.Severity) []models.Finding {
	out := []models.Finding{}

	for _, f := range findings {
		if f.Severity.Rank() >= min.Rank() {
			out = append(out, f)
		}
	}

	return out
}

// HasAtOrAbove reports whether any finding is at or above the given severity.
func HasAtOrAbove(findings []models.Finding, min models.Severity) bool {
	for _, finding := range findings {
		if finding.Severity.Rank() >= min.Rank() {
			return true
		}
	}

	return false
}

// RestrictRootCauses keeps only the links to the given findings and drops causes left explaining
// nothing.
func RestrictRootCauses(causes []models.RootCause, findings []models.Finding) []models.RootCause {
	visible := make(map[string]bool, len(findings))
	for _, finding := range findings {
		visible[finding.ID] = true
	}

	out := []models.RootCause{}

	for _, cause := range causes {
		var ids []string

		for _, id := range cause.FindingIDs {
			if visible[id] {
				ids = append(ids, id)
			}
		}

		if len(ids) > 0 {
			cause.FindingIDs = ids
			out = append(out, cause)
		}
	}

	return out
}

// NewReport builds a DiagnosticReport with the summary computed from the findings.
func NewReport(clusterName, namespace string, findings []models.Finding, causes []models.RootCause) models.DiagnosticReport {
	if findings == nil {
		findings = []models.Finding{}
	}

	if causes == nil {
		causes = []models.RootCause{}
	}

	report := models.DiagnosticReport{
		ClusterName: clusterName,
		Findings:    findings,
		Namespace:   namespace,
		RootCauses:  causes,
	}

	report.Summary.Total = len(findings)

	for _, finding := range findings {
		switch finding.Severity {
		case models.SeverityCritical:
			report.Summary.Critical++
		case models.SeverityHigh:
			report.Summary.High++
		case models.SeverityMedium:
			report.Summary.Medium++
		case models.SeverityLow:
			report.Summary.Low++
		case models.SeverityInfo:
			report.Summary.Info++
		}
	}

	return report
}
