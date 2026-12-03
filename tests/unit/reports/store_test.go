package reports_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/reports"
)

func diagnosis(cluster, namespace string, findings ...models.Finding) models.DiagnosticReport {
	r := models.DiagnosticReport{ClusterName: cluster, Namespace: namespace, Findings: findings, RootCauses: []models.RootCause{}}
	r.Summary.Total = len(findings)

	for _, f := range findings {
		switch f.Severity {
		case models.SeverityCritical:
			r.Summary.Critical++
		case models.SeverityHigh:
			r.Summary.High++
		}
	}

	return r
}

func finding(id string, severity models.Severity) models.Finding {
	return models.Finding{ID: id, Severity: severity, Title: id, Evidence: []string{"e"}, Resource: models.ObjectRef{Kind: "Pod", Name: id}}
}

func open(t *testing.T, opts ...reports.Option) *reports.SQLiteStore {
	t.Helper()

	store, err := reports.Open(filepath.Join(t.TempDir(), "sub", "kubedoctor.db"), opts...)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	return store
}

func TestCreateAndGet_RoundTripsTheWholeReport(t *testing.T) {
	store := open(t)
	ctx := context.Background()

	in := reports.Report{Title: "Before upgrade", Notes: "baseline", Diagnosis: diagnosis("prod", "shop", finding("a", models.SeverityCritical), finding("b", models.SeverityHigh))}

	created, err := store.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}

	if created.ID == "" || created.CreatedAt.IsZero() || !created.UpdatedAt.Equal(created.CreatedAt) {
		t.Fatalf("server-assigned fields missing: %+v", created)
	}

	got, err := store.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}

	if got.Title != "Before upgrade" || got.Notes != "baseline" {
		t.Errorf("metadata: %+v", got)
	}

	if len(got.Diagnosis.Findings) != 2 || got.Diagnosis.Findings[0].ID != "a" || got.Diagnosis.Findings[0].Resource.Name != "a" || got.Diagnosis.Summary.Critical != 1 {
		t.Errorf("diagnosis was not preserved: %+v", got.Diagnosis)
	}
}

func TestCreate_IDsAreUniqueAndUnguessable(t *testing.T) {
	store := open(t)
	seen := map[string]bool{}

	for range 50 {
		created, err := store.Create(context.Background(), reports.Report{Title: "t", Diagnosis: diagnosis("c", "")})
		if err != nil {
			t.Fatal(err)
		}

		if len(created.ID) != 32 || seen[created.ID] {
			t.Fatalf("bad or repeated id %q", created.ID)
		}

		seen[created.ID] = true
	}
}

func TestCreate_IgnoresACallerSuppliedID(t *testing.T) {
	store := open(t)

	created, err := store.Create(context.Background(), reports.Report{ID: "chosen", Title: "t", Diagnosis: diagnosis("c", "")})
	if err != nil {
		t.Fatal(err)
	}

	if created.ID == "chosen" {
		t.Error("the store must assign ids")
	}
}

func TestCreate_Validation(t *testing.T) {
	store := open(t)

	tests := []struct {
		name string
		in   reports.Report
	}{
		{"empty title", reports.Report{Title: "  ", Diagnosis: diagnosis("c", "")}},
		{"long title", reports.Report{Title: strings.Repeat("x", reports.MaxTitleLength+1), Diagnosis: diagnosis("c", "")}},
		{"long notes", reports.Report{Title: "t", Notes: strings.Repeat("x", reports.MaxNotesLength+1), Diagnosis: diagnosis("c", "")}},
		{"control character in title", reports.Report{Title: "a\x00b", Diagnosis: diagnosis("c", "")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := store.Create(context.Background(), tt.in); !errors.Is(err, reports.ErrInvalid) {
				t.Errorf("got %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCreate_TitleIsTrimmedAndNotesKeepNewlines(t *testing.T) {
	store := open(t)

	created, err := store.Create(context.Background(), reports.Report{Title: "  padded  ", Notes: "line one\nline two", Diagnosis: diagnosis("c", "")})
	if err != nil {
		t.Fatal(err)
	}

	if created.Title != "padded" || created.Notes != "line one\nline two" {
		t.Errorf("got %q / %q", created.Title, created.Notes)
	}
}

func TestGet_Missing(t *testing.T) {
	store := open(t)

	if _, err := store.Get(context.Background(), "nope"); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestList_NewestFirstWithSummaries(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store := open(t, reports.WithClock(func() time.Time { now = now.Add(time.Minute); return now }))
	ctx := context.Background()

	for _, title := range []string{"first", "second", "third"} {
		if _, err := store.Create(ctx, reports.Report{Title: title, Diagnosis: diagnosis("prod", "shop", finding(title, models.SeverityCritical))}); err != nil {
			t.Fatal(err)
		}
	}

	list, err := store.List(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(list) != 3 || list[0].Title != "third" || list[2].Title != "first" {
		t.Fatalf("order: %+v", list)
	}

	if list[0].ClusterName != "prod" || list[0].Namespace != "shop" || list[0].Findings.Critical != 1 || list[0].Findings.Total != 1 {
		t.Errorf("summary: %+v", list[0])
	}
}

func TestList_EmptyIsAnEmptySliceNotNil(t *testing.T) {
	list, err := open(t).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if list == nil || len(list) != 0 {
		t.Errorf("got %#v", list)
	}
}

func TestUpdate_ChangesOnlyWhatWasGiven(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store := open(t, reports.WithClock(func() time.Time { now = now.Add(time.Hour); return now }))
	ctx := context.Background()

	created, _ := store.Create(ctx, reports.Report{Title: "old", Notes: "keep", Diagnosis: diagnosis("c", "")})

	title := "new"

	updated, err := store.Update(ctx, created.ID, reports.Update{Title: &title})
	if err != nil {
		t.Fatal(err)
	}

	if updated.Title != "new" || updated.Notes != "keep" {
		t.Errorf("got %+v", updated)
	}

	if !updated.UpdatedAt.After(created.UpdatedAt) || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("timestamps: created %v updated %v", updated.CreatedAt, updated.UpdatedAt)
	}

	empty := ""

	cleared, err := store.Update(ctx, created.ID, reports.Update{Notes: &empty})
	if err != nil || cleared.Notes != "" || cleared.Title != "new" {
		t.Errorf("clearing notes: %+v %v", cleared, err)
	}
}

func TestUpdate_RejectsInvalidAndMissing(t *testing.T) {
	store := open(t)
	ctx := context.Background()
	created, _ := store.Create(ctx, reports.Report{Title: "t", Diagnosis: diagnosis("c", "")})

	blank := " "
	if _, err := store.Update(ctx, created.ID, reports.Update{Title: &blank}); !errors.Is(err, reports.ErrInvalid) {
		t.Errorf("blank title: %v", err)
	}

	got, _ := store.Get(ctx, created.ID)
	if got.Title != "t" {
		t.Error("an invalid update must not change anything")
	}

	title := "x"
	if _, err := store.Update(ctx, "missing", reports.Update{Title: &title}); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}

	if _, err := store.Update(ctx, created.ID, reports.Update{}); !errors.Is(err, reports.ErrInvalid) {
		t.Errorf("empty update: %v", err)
	}
}

func TestDelete(t *testing.T) {
	store := open(t)
	ctx := context.Background()
	created, _ := store.Create(ctx, reports.Report{Title: "t", Diagnosis: diagnosis("c", "")})

	if err := store.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, created.ID); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("still there: %v", err)
	}

	if err := store.Delete(ctx, created.ID); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestSQLInjectionAttemptsAreStoredAsText(t *testing.T) {
	store := open(t)
	ctx := context.Background()

	created, err := store.Create(ctx, reports.Report{Title: `x'); DROP TABLE reports; --`, Notes: `' OR 1=1 --`, Diagnosis: diagnosis("c", "")})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Get(ctx, `' OR '1'='1`); !errors.Is(err, reports.ErrNotFound) {
		t.Errorf("injection through id: %v", err)
	}

	list, _ := store.List(ctx)
	if len(list) != 1 || list[0].ID != created.ID || !strings.Contains(list[0].Title, "DROP TABLE") {
		t.Errorf("table damaged or title altered: %+v", list)
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kubedoctor.db")

	first, err := reports.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	created, _ := first.Create(context.Background(), reports.Report{Title: "kept", Diagnosis: diagnosis("c", "")})
	_ = first.Close()

	second, err := reports.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()

	if got, err := second.Get(context.Background(), created.ID); err != nil || got.Title != "kept" {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestOpen_CreatesPrivateFileAndDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "kubedoctor.db")

	store, err := reports.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	// A write makes SQLite create its -wal and -shm files, which hold the same data.
	if _, err := store.Create(context.Background(), reports.Report{Title: "t", Diagnosis: diagnosis("c", "")}); err != nil {
		t.Fatal(err)
	}

	matches, _ := filepath.Glob(path + "*")
	if len(matches) < 2 {
		t.Fatalf("expected the database and its side files, got %v", matches)
	}

	for _, name := range matches {
		if info, _ := os.Stat(name); info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is readable by others: %v", filepath.Base(name), info.Mode().Perm())
		}
	}

	file, _ := os.Stat(path)
	dir, _ := os.Stat(filepath.Dir(path))

	// Reports describe the cluster, so only the owner may read them.
	if file.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
		t.Errorf("file %v dir %v", file.Mode().Perm(), dir.Mode().Perm())
	}
}

func TestOpen_RejectsANonDatabaseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kubedoctor.db")
	if err := os.WriteFile(path, []byte("this is not sqlite, just text, long enough to look like a header....................."), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := reports.Open(path); err == nil {
		t.Error("expected an error")
	}
}

func TestClosedStoreReturnsErrors(t *testing.T) {
	store := open(t)
	_ = store.Close()

	if _, err := store.List(context.Background()); err == nil {
		t.Error("expected an error from a closed store")
	}
}
