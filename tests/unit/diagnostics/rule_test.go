package diagnostics_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type stubRule struct {
	id       string
	findings []models.Finding
	got      *diagnostics.Snapshot
}

func (s *stubRule) ID() string { return s.id }
func (s *stubRule) Evaluate(snap diagnostics.Snapshot) []models.Finding {
	if s.got != nil {
		*s.got = snap
	}
	return s.findings
}

func finding(sev models.Severity, ns, name string) models.Finding {
	return models.Finding{Severity: sev, Resource: models.ObjectRef{Namespace: ns, Name: name}}
}

func TestSeverityRank(t *testing.T) {
	order := []models.Severity{models.SeverityInfo, models.SeverityLow, models.SeverityMedium, models.SeverityHigh, models.SeverityCritical}
	for i := 1; i < len(order); i++ {
		if order[i].Rank() <= order[i-1].Rank() {
			t.Errorf("%s should outrank %s", order[i], order[i-1])
		}
	}

	if models.Severity("bogus").Rank() >= models.SeverityInfo.Rank() {
		t.Error("unknown severity should rank below info")
	}
}

func TestRegistry_Register(t *testing.T) {
	r := diagnostics.NewRegistry()

	if err := r.Register(nil); err == nil {
		t.Error("nil rule should be rejected")
	}

	if err := r.Register(&stubRule{}); err == nil {
		t.Error("empty ID should be rejected")
	}

	if err := r.Register(&stubRule{id: "a"}); err != nil {
		t.Fatal(err)
	}

	if err := r.Register(&stubRule{id: "a"}); err == nil {
		t.Error("duplicate ID should be rejected")
	}

	_ = r.Register(&stubRule{id: "b"})

	if ids := r.IDs(); len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Errorf("IDs = %v", ids)
	}
}

func TestRegistry_RunEmpty(t *testing.T) {
	if got := diagnostics.NewRegistry().Run(diagnostics.Snapshot{}); len(got) != 0 {
		t.Errorf("got %d findings", len(got))
	}
}

func TestRegistry_RunStampsRuleIDAndPassesSnapshot(t *testing.T) {
	var seen diagnostics.Snapshot

	r := diagnostics.NewRegistry()
	_ = r.Register(&stubRule{id: "my-rule", findings: []models.Finding{finding(models.SeverityLow, "ns", "x")}, got: &seen})

	snap := diagnostics.Snapshot{Pods: []models.Pod{{Name: "p"}}}
	got := r.Run(snap)

	if len(got) != 1 || got[0].RuleID != "my-rule" {
		t.Errorf("findings: %+v", got)
	}

	if len(seen.Pods) != 1 || seen.Pods[0].Name != "p" {
		t.Errorf("rule did not receive snapshot: %+v", seen)
	}
}

func TestRegistry_RunOrdering(t *testing.T) {
	r := diagnostics.NewRegistry()
	_ = r.Register(&stubRule{id: "r1", findings: []models.Finding{
		finding(models.SeverityLow, "a", "z"),
		finding(models.SeverityCritical, "b", "b"),
		finding(models.SeverityCritical, "a", "b"),
	}})

	_ = r.Register(&stubRule{id: "r2", findings: []models.Finding{
		finding(models.SeverityCritical, "a", "a"),
		finding(models.SeverityCritical, "a", "b"), // same resource as r1's: rule ID breaks the tie
		finding(models.SeverityInfo, "a", "a"),
	}})

	got := r.Run(diagnostics.Snapshot{})

	want := []struct {
		sev        models.Severity
		ns, n, rid string
	}{
		{models.SeverityCritical, "a", "a", "r2"},
		{models.SeverityCritical, "a", "b", "r1"},
		{models.SeverityCritical, "a", "b", "r2"},
		{models.SeverityCritical, "b", "b", "r1"},
		{models.SeverityLow, "a", "z", "r1"},
		{models.SeverityInfo, "a", "a", "r2"},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d findings, want %d", len(got), len(want))
	}

	for i, w := range want {
		g := got[i]
		if g.Severity != w.sev || g.Resource.Namespace != w.ns || g.Resource.Name != w.n || g.RuleID != w.rid {
			t.Errorf("[%d] got %s %s/%s %s, want %s %s/%s %s", i,
				g.Severity, g.Resource.Namespace, g.Resource.Name, g.RuleID, w.sev, w.ns, w.n, w.rid)
		}
	}
}
