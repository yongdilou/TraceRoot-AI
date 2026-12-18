package logsearch

import (
	"context"
	"errors"
	"fmt"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/elasticsearch"
)

var ErrNotReady = errors.New("log search service is not ready")

type Searcher interface {
	Search(ctx context.Context, index string, query []byte) (elasticsearch.SearchResult, error)
}

type EvidenceRecorder interface {
	CreateLogEvidence(ctx context.Context, projectID string, hit elasticsearch.Hit, search NormalizedSearch) (string, error)
}

type Service struct {
	searcher Searcher
	evidence EvidenceRecorder
	fields   FieldNames
}

type Event struct {
	EvidenceID string         `json:"evidence_id"`
	Index      string         `json:"index"`
	DocumentID string         `json:"document_id"`
	Timestamp  any            `json:"timestamp,omitempty"`
	Source     map[string]any `json:"source"`
}

type SearchResponse struct {
	Took     int     `json:"took"`
	TimedOut bool    `json:"timed_out"`
	Total    int64   `json:"total"`
	Events   []Event `json:"events"`
}

func NewService(searcher Searcher, evidence EvidenceRecorder, fields FieldNames) *Service {
	if fields.Timestamp == "" { fields = DefaultFieldNames() }
	return &Service{searcher: searcher, evidence: evidence, fields: fields}
}

func (s *Service) Search(ctx context.Context, input SearchInput) (SearchResponse, error) {
	if s == nil || s.searcher == nil || s.evidence == nil {
		return SearchResponse{}, ErrNotReady
	}
	normalized, err := Normalize(input)
	if err != nil { return SearchResponse{}, err }
	query, err := BuildQuery(normalized, s.fields)
	if err != nil { return SearchResponse{}, err }
	result, err := s.searcher.Search(ctx, normalized.Index, query)
	if err != nil { return SearchResponse{}, fmt.Errorf("search runtime logs: %w", err) }

	response := SearchResponse{
		Took: result.Took, TimedOut: result.TimedOut, Total: result.Total,
		Events: make([]Event, 0, len(result.Hits)),
	}
	for _, hit := range result.Hits {
		hit.Source = elasticsearch.RedactSource(hit.Source)
		evidenceID, err := s.evidence.CreateLogEvidence(ctx, normalized.ProjectID, hit, normalized)
		if err != nil {
			return SearchResponse{}, fmt.Errorf("persist log evidence for document %s: %w", hit.ID, err)
		}
		event := Event{
			EvidenceID: evidenceID, Index: hit.Index, DocumentID: hit.ID,
			Source: hit.Source,
		}
		if value, ok := hit.Source[s.fields.Timestamp]; ok {
			event.Timestamp = value
		}
		response.Events = append(response.Events, event)
	}
	return response, nil
}
