package cli_test

import (
	"encoding/json"
	"strings"
	"testing"
)

type remediationResult struct {
	RootCauses []struct {
		Kind         string
		Remediations []struct {
			Title       string
			Description string
			Commands    []struct {
				Verb, Resource, Name, Namespace string
				Flags                           []string
			}
		}
	}
}

func TestDiagnose_RemediationsInJSON(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "json", "info", "")
	if err != nil {
		t.Fatal(err)
	}

	var r remediationResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}

	found := false
	for _, c := range r.RootCauses {
		if len(c.Remediations) == 0 {
			t.Errorf("%s has no remediations", c.Kind)
		}
		for _, rem := range c.Remediations {
			if rem.Title == "" || rem.Description == "" {
				t.Errorf("%s: incomplete remediation %+v", c.Kind, rem)
			}
		}
		if c.Kind == "ImagePullFailure" {
			found = true
			first := c.Remediations[0].Commands[0]
			// Pre-filled with the real resource from the cluster.
			if first.Verb != "describe" || first.Resource != "pod" || first.Name != "db-1" || first.Namespace != "team-b" {
				t.Errorf("command not pre-filled from the cause: %+v", first)
			}
		}
	}
	if !found {
		t.Error("expected an ImagePullFailure cause")
	}
}

func TestDiagnose_RemediationsInTable(t *testing.T) {
	out, err := diagnoseVerbose(t, diagCluster(t), "", "info")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Recommended steps:", "$ kubectl describe pod db-1 -n team-b", "$ kubectl logs pod/api -n team-a --previous"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDiagnose_RemediationsFollowMinSeverity(t *testing.T) {
	// A cause whose findings are all filtered out disappears with its remediations.
	out, _ := diagnose(t, mediumOnlyCluster(t), "", "table", "high", "")
	if strings.Contains(out, "Recommended steps:") || strings.Contains(out, "$ kubectl") {
		t.Errorf("got:\n%s", out)
	}
}

func TestDiagnose_DefaultOutputIsConcise(t *testing.T) {
	out, err := diagnose(t, diagCluster(t), "", "table", "info", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FINDINGS", "ROOT CAUSES", "1. ", "(cause ", "Next:   kubectl describe pod db-1 -n team-b", "Reason: pull access denied", "Run with --verbose"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Recommended steps:", "Located at:", "Rule:  "} {
		if strings.Contains(out, unwanted) {
			t.Errorf("default output should not contain %q:\n%s", unwanted, out)
		}
	}
}

func TestDiagnose_VerboseFlagAndShorthand(t *testing.T) {
	kc := diagCluster(t)

	for _, flag := range []string{"--verbose", "-v"} {
		out, err := run(t, "diagnose", "--kubeconfig", kc, "--namespace", "", "--output", "table", "--min-severity", "info", "--fail-on", "", flag)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Recommended steps:") || strings.Contains(out, "Run with --verbose") {
			t.Errorf("%s should give the full report:\n%s", flag, out)
		}
	}
}

func TestDiagnose_VerboseDoesNotChangeJSON(t *testing.T) {
	kc := diagCluster(t)

	plain, err := diagnose(t, kc, "", "json", "info", "")
	if err != nil {
		t.Fatal(err)
	}
	verbose, err := run(t, "diagnose", "--kubeconfig", kc, "--namespace", "", "--output", "json", "--min-severity", "info", "--fail-on", "", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	if plain != verbose {
		t.Error("JSON output must be identical regardless of --verbose")
	}
	if !strings.Contains(plain, "insufficient") && !strings.Contains(plain, "evidence") {
		t.Error("JSON must keep complete evidence")
	}
}
