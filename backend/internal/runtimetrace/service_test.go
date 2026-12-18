package runtimetrace

import (
	"context"
	"testing"
)

type storeStub struct {
	spans []Span
	filter SpanFilter
	insertErr error
}

func (s *storeStub) InsertTraceEvidence(_ context.Context, _ string, spans []Span) (IngestResult, error) {
	s.spans = append([]Span(nil), spans...)
	return IngestResult{EvidenceID:"evidence-1", IngestedSpans:len(spans)}, s.insertErr
}
func (s *storeStub) ListRuntimeSpans(_ context.Context, filter SpanFilter) ([]SpanView, error) {
	s.filter = filter
	return []SpanView{{TraceID:filter.TraceID, ServiceName:filter.ServiceName}}, nil
}

func TestServiceIngestRequiresProjectAndNormalizesPayload(t *testing.T) {
	store := &storeStub{}
	service := NewService(store)
	result, err := service.IngestOTLP(context.Background(), "d9428888-122b-4c91-b2c5-7e4f2e7f4c11", []byte(validOTLP))
	if err != nil { t.Fatal(err) }
	if result.EvidenceID != "evidence-1" || result.IngestedSpans != 1 || len(store.spans) != 1 {
		t.Fatalf("unexpected ingest result: %#v spans=%#v", result, store.spans)
	}
	if _, err := service.IngestOTLP(context.Background(), "not-a-project", []byte(validOTLP)); err == nil {
		t.Fatal("invalid project UUID must be rejected")
	}
}

func TestServiceListRequiresBoundedCorrelationAnchor(t *testing.T) {
	store := &storeStub{}
	service := NewService(store)
	if _, err := service.List(context.Background(), SpanFilter{ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11"}); err == nil {
		t.Fatal("empty search must be rejected")
	}
	page, err := service.List(context.Background(), SpanFilter{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		TraceID:"0123456789ABCDEF0123456789ABCDEF",
	})
	if err != nil { t.Fatal(err) }
	if page.Count != 1 || store.filter.TraceID != "0123456789abcdef0123456789abcdef" || store.filter.Limit != 100 {
		t.Fatalf("unexpected span list normalization: %#v / %#v", page, store.filter)
	}
	if _, err := service.List(context.Background(), SpanFilter{
		ProjectID:"d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		TraceID:"0123456789abcdef0123456789abcdef", Limit:201,
	}); err == nil {
		t.Fatal("excessive page size must be rejected")
	}
}
