package runtimetrace

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrInvalidRequest = errors.New("invalid runtime trace request")
	projectIDPattern = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
)

type Store interface {
	InsertTraceEvidence(context.Context, string, []Span) (IngestResult, error)
	ListRuntimeSpans(context.Context, SpanFilter) ([]SpanView, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) IngestOTLP(ctx context.Context, projectID string, payload []byte) (IngestResult, error) {
	projectID = strings.TrimSpace(projectID)
	if !projectIDPattern.MatchString(projectID) {
		return IngestResult{}, fmt.Errorf("%w: X-TraceRoot-Project-ID must be a project UUID", ErrInvalidRequest)
	}
	spans, err := ParseOTLPJSON(payload)
	if err != nil {
		return IngestResult{}, err
	}
	if s == nil || s.store == nil {
		return IngestResult{}, errors.New("runtime trace evidence store is not configured")
	}
	result, err := s.store.InsertTraceEvidence(ctx, projectID, spans)
	if err != nil {
		return IngestResult{}, err
	}
	return result, nil
}

func (s *Service) List(ctx context.Context, filter SpanFilter) (SpanPage, error) {
	filter.ProjectID = strings.TrimSpace(filter.ProjectID)
	filter.TraceID = strings.ToLower(strings.TrimSpace(filter.TraceID))
	filter.ServiceName = strings.TrimSpace(filter.ServiceName)
	if !projectIDPattern.MatchString(filter.ProjectID) {
		return SpanPage{}, ErrInvalidRequest
	}
	if filter.TraceID == "" && filter.ServiceName == "" {
		return SpanPage{}, fmt.Errorf("%w: trace_id or service_name is required", ErrInvalidRequest)
	}
	if filter.TraceID != "" && (!traceIDPattern.MatchString(filter.TraceID) || isZeroHex(filter.TraceID)) {
		return SpanPage{}, fmt.Errorf("%w: trace_id must be a non-zero 32-character hexadecimal value", ErrInvalidRequest)
	}
	if len(filter.ServiceName) > 256 {
		return SpanPage{}, ErrInvalidRequest
	}
	if filter.Limit == 0 {
		filter.Limit = 100
	}
	if filter.Limit < 1 || filter.Limit > 200 {
		return SpanPage{}, fmt.Errorf("%w: limit must be between 1 and 200", ErrInvalidRequest)
	}
	if s == nil || s.store == nil {
		return SpanPage{}, errors.New("runtime trace evidence store is not configured")
	}
	items, err := s.store.ListRuntimeSpans(ctx, filter)
	if err != nil {
		return SpanPage{}, err
	}
	return SpanPage{Items: items, Count: len(items)}, nil
}
