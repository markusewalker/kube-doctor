package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	valueIndent      = "             "
	maxEvidenceWidth = 110
	maxNextLines     = 4
)

// writeConcise is a function that renders findings as one-line entries pointing at numbered root
// causes.
func writeConcise(w io.Writer, report models.DiagnosticReport) {
	causeNumbers := map[string][]int{}

	for i, c := range report.RootCauses {
		for _, id := range c.FindingIDs {
			causeNumbers[id] = append(causeNumbers[id], i+1)
		}
	}

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "FINDINGS")

	for _, finding := range report.Findings {
		line := FormatRef(finding.Resource)
		if finding.Description != "" {
			line += " - " + finding.Description
		}

		if numbers := causeNumbers[finding.ID]; len(numbers) > 0 {
			line += "  (" + causeLabel(numbers) + ")"
		}

		_, _ = fmt.Fprintf(w, "  [%s] %s\n", strings.ToUpper(string(finding.Severity)), finding.Title)
		_, _ = fmt.Fprintf(w, "      %s\n", line)
	}

	for i, c := range report.RootCauses {
		if i == 0 {
			_, _ = fmt.Fprintln(w)
			_, _ = fmt.Fprintln(w, "ROOT CAUSES")
		}

		_, _ = fmt.Fprintln(w)
		_, _ = fmt.Fprintf(w, "  %d. %s (%s confidence)\n", i+1, c.Kind, c.Confidence)
		_, _ = fmt.Fprintf(w, "     %s\n", c.Summary)

		if len(c.FindingIDs) > 1 {
			_, _ = fmt.Fprintf(w, "     Explains %d findings\n", len(c.FindingIDs))
		}

		// One line of explanation per cause: the key reason when known, otherwise the first evidence line.
		if c.Reason != "" {
			_, _ = fmt.Fprintf(w, "     Reason: %s\n", c.Reason)
		} else {
			writeWhy(w, c)
		}

		writeNext(w, c)
	}

	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "Run with --verbose for full evidence and guidance.")
}

func causeLabel(numbers []int) string {
	parts := make([]string, len(numbers))
	for i, n := range numbers {
		parts[i] = fmt.Sprint(n)
	}

	if len(parts) == 1 {
		return "cause " + parts[0]
	}

	return "causes " + strings.Join(parts, ", ")
}

func writeWhy(w io.Writer, c models.RootCause) {
	if len(c.Evidence) > 0 {
		_, _ = fmt.Fprintf(w, "     Why:    %s\n", truncate(c.Evidence[0], maxEvidenceWidth))
	}
}

// writeNext lists the commands to run, in remediation order.
func writeNext(w io.Writer, c models.RootCause) {
	var lines []string

	seen := map[string]bool{}

	for _, remediation := range c.Remediations {
		if len(remediation.Commands) == 0 {
			lines = append(lines, "- "+remediation.Title)

			continue
		}

		for _, cmd := range remediation.Commands {
			if s := cmd.String(); !seen[s] {
				seen[s] = true
				lines = append(lines, s)
			}
		}
	}

	for i, line := range lines {
		if i == maxNextLines {
			_, _ = fmt.Fprintf(w, "%s(+%d more step(s))\n", valueIndent, len(lines)-maxNextLines)

			break
		}

		label := "     Next:   "
		if i > 0 {
			label = valueIndent
		}

		_, _ = fmt.Fprintf(w, "%s%s\n", label, line)
	}
}

// truncate is a function that shortens s to at most max characters, ending with "..." when cut.
func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}

	return string(runes[:max-3]) + "..."
}
