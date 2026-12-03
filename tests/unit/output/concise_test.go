package output_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/output"
)

const longPullError = `pod kube-system/coredns-7cfb7bc9c7-268zp container "coredns" is waiting: ImagePullBackOff Back-off pulling image "rancher/mirrored-coredns-corednns:1.14.7": ErrImagePull: failed to pull and unpack image "docker.io/rancher/mirrored-coredns-corednns:1.14.7": failed to resolve reference: pull access denied, repository does not exist or may require authorization: server message: insufficient_scope: authorization failed`

func concise(report models.DiagnosticReport) string {
	var buf bytes.Buffer
	output.WriteDiagnosticReport(&buf, report, output.Options{})
	return buf.String()
}

func corednsReport() models.DiagnosticReport {
	pod := models.ObjectRef{Kind: "Pod", Namespace: "kube-system", Name: "coredns-7cfb7bc9c7-268zp"}
	finding := models.Finding{
		ID: "deployment-unavailable:Deployment/kube-system/coredns", RuleID: "deployment-unavailable", Severity: models.SeverityCritical,
		Title: "Deployment has unavailable replicas", Description: "0 of 1 desired replicas are available.",
		Resource: models.ObjectRef{Kind: "Deployment", Namespace: "kube-system", Name: "coredns"},
		Evidence: []string{"desired=1 updated=1 ready=0 available=0"},
	}
	cause := models.RootCause{
		ID: "ImagePullFailure:" + pod.Key(), Kind: models.CauseImagePullFailure, Resource: pod,
		Summary:    "Pod kube-system/coredns-7cfb7bc9c7-268zp cannot pull its container image",
		Confidence: models.ConfidenceHigh, ConfidenceReason: "the container state and 3 pull-failure event(s) agree",
		Reason:     `pull access denied, repository does not exist or may require authorization (image "rancher/mirrored-coredns-corednns:1.14.7")`,
		FindingIDs: []string{finding.ID},
		Evidence:   []string{longPullError, "event Failed (x158): Error: ImagePullBackOff", "event Failed (x10): Error: ErrImagePull"},
		Remediations: []models.Remediation{
			{Title: "Check the image reference", Description: "A long paragraph of guidance that belongs in verbose mode only.",
				Commands: []models.Command{{Verb: "describe", Resource: "pod", Name: pod.Name, Namespace: pod.Namespace}}},
			{Title: "Verify registry access", Description: "Another paragraph.",
				Commands: []models.Command{{Verb: "get", Resource: "pod", Name: pod.Name, Namespace: pod.Namespace, Flags: []string{"-o=yaml"}}}},
		},
	}

	return diagnostics.NewReport("default", "", []models.Finding{finding}, []models.RootCause{cause})
}

func TestConcise_RealWorldCoreDNS(t *testing.T) {
	out := concise(corednsReport())
	t.Logf("\n%s", out)

	for _, want := range []string{
		"FINDINGS",
		"[CRITICAL] Deployment has unavailable replicas",
		"Deployment kube-system/coredns - 0 of 1 desired replicas are available.  (cause 1)",
		"ROOT CAUSES",
		"1. ImagePullFailure (high confidence)",
		"Pod kube-system/coredns-7cfb7bc9c7-268zp cannot pull its container image",
		`Reason: pull access denied, repository does not exist or may require authorization (image "rancher/mirrored-coredns-corednns:1.14.7")`,
		"Next:   kubectl describe pod coredns-7cfb7bc9c7-268zp -n kube-system",
		"kubectl get pod coredns-7cfb7bc9c7-268zp -n kube-system -o=yaml",
		"Run with --verbose for full evidence and guidance.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}

	for _, unwanted := range []string{
		"Rule:",
		"Detail:",
		"Located at:",
		"Confidence:",
		"Recommended steps:",
		"A long paragraph",
		"[builtin]",
		"deployment-unavailable:Deployment",
		"insufficient_scope",
		"Why:",
		"(+",
		"container \"coredns\" is waiting"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("concise output should not contain %q", unwanted)
		}
	}
}

func TestConcise_WhyFallbackIsOneTruncatedLine(t *testing.T) {
	r := corednsReport()
	r.RootCauses[0].Reason = ""
	out := concise(r)

	if n := strings.Count(out, "Why:"); n != 1 {
		t.Fatalf("expected exactly one Why line, got %d:\n%s", n, out)
	}

	if !strings.Contains(out, "Why:    pod kube-system/coredns") || !strings.Contains(out, "...") {
		t.Errorf("Why should be the first evidence line, truncated:\n%s", out)
	}

	for _, unwanted := range []string{"event Failed (x158)", "(+", "more evidence"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("only the first evidence line belongs in the concise view; found %q:\n%s", unwanted, out)
		}
	}

	for _, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 140 {
			t.Errorf("line too long (%d): %s", len([]rune(line)), line)
		}
	}
}

func TestConcise_ReasonReplacesWhy(t *testing.T) {
	out := concise(corednsReport())

	if strings.Contains(out, "Why:") {
		t.Errorf("a known reason makes the Why line redundant:\n%s", out)
	}

	reason := strings.Index(out, "Reason: ")
	if reason < 0 {
		t.Fatalf("no Reason line:\n%s", out)
	}

	line := out[reason : reason+strings.Index(out[reason:], "\n")]
	if !strings.Contains(line, "repository does not exist or may require authorization") || !strings.Contains(line, "corednns:1.14.7") || strings.Contains(line, "...") {
		t.Errorf("reason line: %q", line)
	}

	col := func(prefix string) int {
		for l := range strings.SplitSeq(out, "\n") {
			if strings.Contains(l, prefix) {
				return strings.Index(l, prefix) + len(prefix)
			}
		}
		return -1
	}

	if col("Reason: ") != col("Next:   ") {
		t.Errorf("labels are not aligned:\n%s", out)
	}
}

func TestConcise_WhyAlignsWithNext(t *testing.T) {
	r := corednsReport()
	r.RootCauses[0].Reason = ""
	out := concise(r)

	col := func(prefix string) int {
		for l := range strings.SplitSeq(out, "\n") {
			if strings.Contains(l, prefix) {
				return strings.Index(l, prefix) + len(prefix)
			}
		}
		return -1
	}

	if col("Why:    ") != col("Next:   ") {
		t.Errorf("labels are not aligned:\n%s", out)
	}
}

func TestConcise_NoReasonAndNoEvidenceShowsNeither(t *testing.T) {
	r := corednsReport()
	r.RootCauses[0].Reason = ""
	r.RootCauses[0].Evidence = nil

	if out := concise(r); strings.Contains(out, "Why:") || strings.Contains(out, "Reason:") {
		t.Errorf("got:\n%s", out)
	}
}

func TestConcise_SharedCauseAppearsOnce(t *testing.T) {
	node := models.ObjectRef{Kind: "Node", Name: "worker-1"}
	var findings []models.Finding
	var ids []string

	for i := range 10 {
		id := fmt.Sprintf("pod-pending:Pod/ns/p%d", i)
		ids = append(ids, id)
		findings = append(findings, models.Finding{ID: id, Severity: models.SeverityHigh, Title: "Pod cannot be scheduled",
			Resource: models.ObjectRef{Kind: "Pod", Namespace: "ns", Name: fmt.Sprintf("p%d", i)}, Description: "not running"})
	}

	cause := models.RootCause{ID: "NodeNotReady:Node/worker-1", Kind: models.CauseNodeNotReady, Resource: node, Summary: "Node worker-1 is not Ready",
		Confidence: models.ConfidenceHigh, FindingIDs: ids, Evidence: []string{"node \"worker-1\" is not Ready"},
		Remediations: []models.Remediation{{Title: "Check the node",
			Commands: []models.Command{{Verb: "describe", Resource: "node", Name: "worker-1"}}}}}

	out := concise(diagnostics.NewReport("c", "", findings, []models.RootCause{cause}))

	if n := strings.Count(out, "kubectl describe node worker-1"); n != 1 {
		t.Errorf("advice repeated %d times:\n%s", n, out)
	}

	if n := strings.Count(out, "Node worker-1 is not Ready"); n != 1 {
		t.Errorf("cause summary repeated %d times", n)
	}

	if n := strings.Count(out, "(cause 1)"); n != 10 {
		t.Errorf("every finding should point at the cause, got %d", n)
	}

	if !strings.Contains(out, "Explains 10 findings") {
		t.Errorf("missing explains line:\n%s", out)
	}
}

func TestConcise_FindingWithMultipleOrNoCauses(t *testing.T) {
	f1 := models.Finding{ID: "f1", Severity: models.SeverityHigh, Title: "T1", Resource: models.ObjectRef{Kind: "Pod", Namespace: "n", Name: "a"}}
	f2 := models.Finding{ID: "f2", Severity: models.SeverityLow, Title: "T2", Resource: models.ObjectRef{Kind: "Pod", Namespace: "n", Name: "b"}}
	causes := []models.RootCause{
		{ID: "c1", Kind: models.CauseOOMKilled, Confidence: models.ConfidenceHigh, FindingIDs: []string{"f1"}},
		{ID: "c2", Kind: models.CauseNodeNotReady, Confidence: models.ConfidenceLow, FindingIDs: []string{"f1"}},
	}
	out := concise(diagnostics.NewReport("c", "", []models.Finding{f1, f2}, causes))

	if !strings.Contains(out, "(causes 1, 2)") {
		t.Errorf("finding with two causes:\n%s", out)
	}

	if !strings.Contains(out, "Pod n/b") || strings.Contains(strings.Split(out, "Pod n/b")[1][:20], "cause") {
		t.Errorf("finding without a cause:\n%s", out)
	}
}

func TestConcise_NoCausesOmitsRootCauseSection(t *testing.T) {
	f := models.Finding{ID: "f", Severity: models.SeverityMedium, Title: "T", Resource: models.ObjectRef{Kind: "Pod", Namespace: "n", Name: "a"}}
	if out := concise(diagnostics.NewReport("c", "", []models.Finding{f}, nil)); strings.Contains(out, "ROOT CAUSES") || !strings.Contains(out, "FINDINGS") {
		t.Errorf("got:\n%s", out)
	}
}

func TestConcise_NextStepsCapAndTextOnlyAdvice(t *testing.T) {
	var rems []models.Remediation
	for i := range 6 {
		rems = append(rems, models.Remediation{Title: fmt.Sprintf("step %d", i),
			Commands: []models.Command{{Verb: "get", Resource: "pods", Name: fmt.Sprintf("p%d", i)}}})
	}
	rems = append(rems, models.Remediation{Title: "Restart the workload manually", Description: "text only"})
	rems = append(rems, models.Remediation{Title: "dup", Commands: []models.Command{{Verb: "get", Resource: "pods", Name: "p0"}}})

	f := models.Finding{ID: "f", Severity: models.SeverityHigh, Title: "T", Resource: models.ObjectRef{Kind: "Pod", Namespace: "n", Name: "a"}}
	c := models.RootCause{ID: "c", Kind: models.CauseOOMKilled, Confidence: models.ConfidenceHigh, FindingIDs: []string{"f"}, Remediations: rems}
	out := concise(diagnostics.NewReport("c", "", []models.Finding{f}, []models.RootCause{c}))

	if strings.Count(out, "kubectl get pods") != 4 || !strings.Contains(out, "(+3 more step(s))") {
		t.Errorf("expected 4 commands then a count of the rest (6 commands + 1 text step - 4 = 3):\n%s", out)
	}

	if strings.Count(out, "kubectl get pods p0") != 1 {
		t.Errorf("duplicate command listed twice:\n%s", out)
	}

	textOnly := models.RootCause{ID: "c", Kind: models.CauseOOMKilled, Confidence: models.ConfidenceHigh, FindingIDs: []string{"f"},
		Remediations: []models.Remediation{{Title: "Raise the memory limit", Description: "x"}}}
	if out := concise(diagnostics.NewReport("c", "", []models.Finding{f}, []models.RootCause{textOnly})); !strings.Contains(out, "Next:   - Raise the memory limit") {
		t.Errorf("text-only advice must still show:\n%s", out)
	}
}

func TestConcise_NoFindingsStillSaysSo(t *testing.T) {
	if out := concise(diagnostics.NewReport("c", "prod", nil, nil)); !strings.Contains(out, "No issues found.") || strings.Contains(out, "--verbose") {
		t.Errorf("got:\n%s", out)
	}
}

func TestVerboseKeepsFullDetail(t *testing.T) {
	var buf bytes.Buffer
	output.WriteDiagnosticReport(&buf, corednsReport(), output.Options{Verbose: true})
	out := buf.String()

	for _, want := range []string{"Rule:      deployment-unavailable", "Located at: Pod kube-system", `Reason:     pull access denied, repository does not exist`, "Confidence: high (the container state", "insufficient_scope", "Recommended steps:", "A long paragraph"} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose output missing %q", want)
		}
	}

	if strings.Contains(out, "Run with --verbose") {
		t.Error("verbose output must not suggest --verbose")
	}
}

func TestConcise_OmitsReasonLineWhenEmpty(t *testing.T) {
	r := corednsReport()
	r.RootCauses[0].Reason = ""

	if out := concise(r); strings.Contains(out, "Reason:") {
		t.Errorf("got:\n%s", out)
	}
}
