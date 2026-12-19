package reconciliation

import (
	"context"
	"errors"
	"testing"
)

type fakeRepository struct {
	items []Item
	truncated bool
	err error
	called bool
	projectID string
	limit int
}
func (f *fakeRepository) ListRevalidationCandidates(_ context.Context, projectID string, limit int) ([]Item, bool, error) {
	f.called, f.projectID, f.limit = true, projectID, limit
	return f.items, f.truncated, f.err
}

func TestPreviewReturnsReadOnlyReport(t *testing.T) {
	repo := &fakeRepository{items: []Item{{SubjectKind: "CLAIM", ReasonCode: "SOURCE_CONTENT_CHANGED"}}, truncated: true}
	service := NewService(repo)
	report, err := service.Preview(context.Background(), "123e4567-e89b-12d3-a456-426614174000", 25)
	if err != nil { t.Fatalf("Preview() error = %v", err) }
	if !repo.called || repo.limit != 25 { t.Fatalf("repository was not called with the requested limit: %+v", repo) }
	if report.ReturnedCount != 1 || len(report.Items) != 1 || !report.Truncated { t.Fatalf("unexpected report: %+v", report) }
	if len(report.Semantics) < 5 { t.Fatalf("expected explicit interpretation limits, got %d", len(report.Semantics)) }
}

func TestPreviewRejectsInvalidInput(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)
	for _, test := range []struct{name, projectID string; limit int}{
		{name: "invalid UUID", projectID: "project", limit: 10},
		{name: "zero limit", projectID: "123e4567-e89b-12d3-a456-426614174000", limit: 0},
		{name: "excessive limit", projectID: "123e4567-e89b-12d3-a456-426614174000", limit: 201},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.Preview(context.Background(), test.projectID, test.limit); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Preview() error = %v, want ErrInvalidInput", err)
			}
		})
	}
	if repo.called { t.Fatal("repository must not be called for invalid input") }
}

func TestPreviewUnavailable(t *testing.T) {
	var service *Service
	if _, err := service.Preview(context.Background(), "123e4567-e89b-12d3-a456-426614174000", 10); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Preview() error = %v, want ErrUnavailable", err)
	}
}
