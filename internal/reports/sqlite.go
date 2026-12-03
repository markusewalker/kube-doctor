package reports

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/markusewalker/kubedoctor/internal/models"
	_ "modernc.org/sqlite"
)

const (
	schema = `
CREATE TABLE IF NOT EXISTS reports (
	id           TEXT PRIMARY KEY,
	title        TEXT NOT NULL,
	notes        TEXT NOT NULL,
	cluster_name TEXT NOT NULL,
	namespace    TEXT NOT NULL,
	created_at   INTEGER NOT NULL,
	updated_at   INTEGER NOT NULL,
	critical     INTEGER NOT NULL,
	high         INTEGER NOT NULL,
	medium       INTEGER NOT NULL,
	low          INTEGER NOT NULL,
	info         INTEGER NOT NULL,
	total        INTEGER NOT NULL,
	root_causes  INTEGER NOT NULL,
	diagnosis    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS reports_created_at ON reports (created_at DESC);
`
)

type Option func(*SQLiteStore)

type SQLiteStore struct {
	db  *sql.DB
	now func() time.Time
}

// WithClock is a function that replaces the time source. Tests use it to get a predictable order.
func WithClock(now func() time.Time) Option {
	return func(s *SQLiteStore) { s.now = now }
}

// Open is a function that, if needed, opens the SQLite database at the given path, creating it if
// it does not exist.
func Open(path string, opts ...Option) (*SQLiteStore, error) {
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create database file: %w", err)
	}

	_ = file.Close()

	query := url.Values{}
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")

	db, err := sql.Open("sqlite", (&url.URL{
		Scheme:   "file",
		Opaque:   filepath.ToSlash(path),
		RawQuery: query.Encode(),
	}).String())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	db.SetMaxOpenConns(1)

	store := &SQLiteStore{db: db, now: func() time.Time { return time.Now().UTC() }}

	for _, opt := range opts {
		opt(store)
	}

	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("prepare database %s: %w", path, err)
	}

	err = os.Chmod(path, 0o600)
	if err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("restrict database permissions: %w", err)
	}

	return store, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func newID() (string, error) {
	raw := make([]byte, 16)

	_, err := rand.Read(raw)
	if err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}

	return hex.EncodeToString(raw), nil
}

// Create is a function that inserts a new report into the database and returns the created report with
// its ID and timestamps set.
func (s *SQLiteStore) Create(ctx context.Context, in Report) (Report, error) {
	title, err := cleanTitle(in.Title)
	if err != nil {
		return Report{}, err
	}

	err = checkNotes(in.Notes)
	if err != nil {
		return Report{}, err
	}

	id, err := newID()
	if err != nil {
		return Report{}, err
	}

	diagnosis, err := json.Marshal(in.Diagnosis)
	if err != nil {
		return Report{}, fmt.Errorf("encode diagnosis: %w", err)
	}

	now := s.now()
	summary := in.Diagnosis.Summary

	_, err = s.db.ExecContext(ctx, `INSERT INTO reports
		(id, title, notes, cluster_name, namespace, created_at, updated_at, critical, high, medium, low, info, total, root_causes, diagnosis)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, title, in.Notes, in.Diagnosis.ClusterName, in.Diagnosis.Namespace, now.UnixNano(), now.UnixNano(),
		summary.Critical, summary.High, summary.Medium, summary.Low, summary.Info, summary.Total, len(in.Diagnosis.RootCauses), string(diagnosis))
	if err != nil {
		return Report{}, fmt.Errorf("save report: %w", err)
	}

	in.ID, in.Title, in.CreatedAt, in.UpdatedAt = id, title, now, now

	return in, nil
}

// Get is a function that retrieves a report by its ID from the database. It returns the report if found,
// or an error if not found or if there was an issue querying the database.
func (s *SQLiteStore) Get(ctx context.Context, id string) (Report, error) {
	var (
		got              Report
		created, updated int64
		diagnosis        string
	)

	err := s.db.QueryRowContext(ctx, `SELECT id, title, notes, created_at, updated_at, diagnosis FROM reports WHERE id = ?`, id).
		Scan(&got.ID, &got.Title, &got.Notes, &created, &updated, &diagnosis)
	if errors.Is(err, sql.ErrNoRows) {
		return Report{}, ErrNotFound
	}

	if err != nil {
		return Report{}, fmt.Errorf("load report: %w", err)
	}

	if err := json.Unmarshal([]byte(diagnosis), &got.Diagnosis); err != nil {
		return Report{}, fmt.Errorf("decode stored diagnosis: %w", err)
	}

	got.CreatedAt, got.UpdatedAt = time.Unix(0, created).UTC(), time.Unix(0, updated).UTC()

	return got, nil
}

// List is a function that retrieves a list of report summaries from the database. It returns the list o
// f summaries or an error if there was an issue querying the database.
func (s *SQLiteStore) List(ctx context.Context) ([]Summary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, cluster_name, namespace, created_at, updated_at,
		critical, high, medium, low, info, total, root_causes FROM reports ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer func() { _ = rows.Close() }()

	list := []Summary{}

	for rows.Next() {
		var (
			item             Summary
			created, updated int64
			finding          models.FindingSummary
		)

		err := rows.Scan(&item.ID, &item.Title, &item.ClusterName, &item.Namespace, &created, &updated,
			&finding.Critical, &finding.High, &finding.Medium, &finding.Low, &finding.Info, &finding.Total,
			&item.RootCauses)
		if err != nil {
			return nil, fmt.Errorf("read report: %w", err)
		}

		item.Findings = finding
		item.CreatedAt, item.UpdatedAt = time.Unix(0, created).UTC(), time.Unix(0, updated).UTC()
		list = append(list, item)
	}

	return list, rows.Err()
}

// Update is a function that updates an existing report in the database.
// It returns the updated report or an error if the update fails.
func (s *SQLiteStore) Update(ctx context.Context, id string, update Update) (Report, error) {
	if update.Title == nil && update.Notes == nil {
		return Report{}, fmt.Errorf("%w: nothing to update", ErrInvalid)
	}

	current, err := s.Get(ctx, id)
	if err != nil {
		return Report{}, err
	}

	if update.Title != nil {
		title, err := cleanTitle(*update.Title)
		if err != nil {
			return Report{}, err
		}

		current.Title = title
	}

	if update.Notes != nil {
		if err := checkNotes(*update.Notes); err != nil {
			return Report{}, err
		}

		current.Notes = *update.Notes
	}

	current.UpdatedAt = s.now()

	if _, err := s.db.ExecContext(ctx, `UPDATE reports SET title = ?, notes = ?, updated_at = ? WHERE id = ?`,
		current.Title, current.Notes, current.UpdatedAt.UnixNano(), id); err != nil {
		return Report{}, fmt.Errorf("update report: %w", err)
	}

	return current, nil
}

// Delete is a function that deletes a report by its ID from the database.
// It returns an error if the deletion fails or if the report is not found.
func (s *SQLiteStore) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM reports WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete report: %w", err)
	}

	if n, _ := result.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}
