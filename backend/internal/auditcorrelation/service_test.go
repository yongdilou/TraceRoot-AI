package auditcorrelation

import (
	"context"
	"errors"
	"testing"
	"time"
	"strings"
)

type repositoryStub struct {
	projectID string
	requestID string
	limit     int
	offset    int
	page      Page
	err       error
	called    bool
}

func (r *repositoryStub) ListByRequestID(_ context.Context, projectID, requestID string, limit, offset int) (Page, error) {
	r.called = true
	r.projectID, r.requestID, r.limit, r.offset = projectID, requestID, limit, offset
	return r.page, r.err
}

func TestListValidatesProjectRequestAndPagination(t *testing.T) {
	repository := &repositoryStub{}
	service := NewService(repository)
	validProject := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"

	tests := []struct {
		name      string
		projectID string
		requestID string
		limit     int
		offset    int
	}{
		{name: "invalid project", projectID: "not-a-uuid", requestID: "request-1", limit: 50},
		{name: "missing request id", projectID: validProject, requestID: "", limit: 50},
		{name: "whitespace request id", projectID: validProject, requestID: "request id", limit: 50},
		{name: "newline request id", projectID: validProject, requestID: "request\nforged", limit: 50},
		{name: "non ASCII request id", projectID: validProject, requestID: "request-é", limit: 50},
		{name: "overlong request id", projectID: validProject, requestID: strings.Repeat("a", 129), limit: 50},
		{name: "zero limit", projectID: validProject, requestID: "request-1", limit: 0},
		{name: "large limit", projectID: validProject, requestID: "request-1", limit: 101},
		{name: "negative offset", projectID: validProject, requestID: "request-1", limit: 50, offset: -1},
		{name: "large offset", projectID: validProject, requestID: "request-1", limit: 50, offset: 100001},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository.called = false
			_, err := service.List(context.Background(), test.projectID, test.requestID, test.limit, test.offset)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
			if repository.called {
				t.Fatal("repository must not be called for invalid input")
			}
		})
	}
}

func TestListPassesExactRequestIDAndReturnsCorrelationSemantics(t *testing.T) {
	repository := &repositoryStub{
		page: Page{
			Items: []Event{{
				EventID: "event-1", Source: "CLAIM", ResourceType: "CLAIM",
				ResourceID: "claim-1", EventType: "CLAIM_CREATED",
				OccurredAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
				RequestID: "request:worker_2",
			}},
			HasMore: true,
		},
	}
	service := NewService(repository)
	const projectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	const requestID = "request:worker_2"

	page, err := service.List(context.Background(), projectID, requestID, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if !repository.called || repository.projectID != projectID || repository.requestID != requestID ||
		repository.limit != 10 || repository.offset != 20 {
		t.Fatalf("unexpected repository arguments: %+v", repository)
	}
	if page.RequestID != requestID || page.CorrelationSemantics != CorrelationSemanticsRequestIDMatchOnly ||
		page.Limit != 10 || page.Offset != 20 || page.NextOffset != 21 || !page.HasMore {
		t.Fatalf("unexpected page metadata: %+v", page)
	}
	if len(page.Items) != 1 || page.Items[0].Source != "CLAIM" {
		t.Fatalf("unexpected events: %+v", page.Items)
	}
}

func TestListRejectsUnavailableRepository(t *testing.T) {
	var service *Service
	if _, err := service.List(context.Background(), "d9428888-122b-4c91-b2c5-7e4f2e7f4c11", "request-1", 50, 0); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}
