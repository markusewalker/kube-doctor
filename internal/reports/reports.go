package reports

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/markusewalker/kubedoctor/internal/models"
)

const (
	MaxNotesLength = 10000
	MaxTitleLength = 120
)

var (
	ErrInvalid  = errors.New("invalid report")
	ErrNotFound = errors.New("report not found")
)

type Report struct {
	CreatedAt time.Time               `json:"createdAt"`
	ID        string                  `json:"id"`
	Notes     string                  `json:"notes"`
	Diagnosis models.DiagnosticReport `json:"diagnosis"`
	Title     string                  `json:"title"`
	UpdatedAt time.Time               `json:"updatedAt"`
}

type Summary struct {
	ClusterName string                `json:"clusterName"`
	CreatedAt   time.Time             `json:"createdAt"`
	Findings    models.FindingSummary `json:"findings"`
	ID          string                `json:"id"`
	Namespace   string                `json:"namespace,omitempty"`
	RootCauses  int                   `json:"rootCauses"`
	Title       string                `json:"title"`
	UpdatedAt   time.Time             `json:"updatedAt"`
}

type Update struct {
	Notes *string
	Title *string
}

type Store interface {
	Close() error
	Create(ctx context.Context, in Report) (Report, error)
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (Report, error)
	List(ctx context.Context) ([]Summary, error)
	Update(ctx context.Context, id string, update Update) (Report, error)
}

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)

	if title == "" {
		return "", fmt.Errorf("%w: a title is required", ErrInvalid)
	}

	if len([]rune(title)) > MaxTitleLength {
		return "", fmt.Errorf("%w: the title is too long", ErrInvalid)
	}

	if strings.ContainsFunc(title, unicode.IsControl) {
		return "", fmt.Errorf("%w: the title contains control characters", ErrInvalid)
	}

	return title, nil
}

// checkNotes validates the notes field of a report.
func checkNotes(notes string) error {
	if len([]rune(notes)) > MaxNotesLength {
		return fmt.Errorf("%w: the notes are too long", ErrInvalid)
	}

	if strings.ContainsFunc(notes, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }) {
		return fmt.Errorf("%w: the notes contain control characters", ErrInvalid)
	}

	return nil
}
