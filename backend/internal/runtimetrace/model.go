package runtimetrace

import "time"

const (
	MaxPayloadBytes = 5 << 20
	MaxSpansPerBatch = 500
)

type Span struct {
	TraceID         string            `json:"trace_id"`
	SpanID          string            `json:"span_id"`
	ParentSpanID    string            `json:"parent_span_id,omitempty"`
	ServiceName     string            `json:"service_name"`
	ServiceNamespace string           `json:"service_namespace,omitempty"`
	ServiceVersion  string            `json:"service_version,omitempty"`
	DeploymentID    string            `json:"deployment_id,omitempty"`
	Environment     string            `json:"environment,omitempty"`
	CommitSHA       string            `json:"commit_sha,omitempty"`
	Name            string            `json:"name"`
	Kind            int32             `json:"kind"`
	StatusCode      int32             `json:"status_code"`
	StartTime       time.Time         `json:"start_time"`
	EndTime         time.Time         `json:"end_time"`
	DurationNS      int64             `json:"duration_ns"`
	Attributes      map[string]string `json:"attributes,omitempty"`
}

type IngestResult struct {
	EvidenceID          string `json:"evidence_id"`
	IngestedSpans       int    `json:"ingested_spans"`
	SnapshotLinkedSpans int    `json:"snapshot_linked_spans"`
	SymbolLinkedSpans   int    `json:"symbol_linked_spans"`
}

type SpanView struct {
	EvidenceID          string            `json:"evidence_id"`
	TraceID             string            `json:"trace_id"`
	SpanID              string            `json:"span_id"`
	ParentSpanID        string            `json:"parent_span_id,omitempty"`
	ServiceName         string            `json:"service_name"`
	ServiceNamespace    string            `json:"service_namespace,omitempty"`
	ServiceVersion      string            `json:"service_version,omitempty"`
	DeploymentID        string            `json:"deployment_id,omitempty"`
	Environment         string            `json:"environment,omitempty"`
	CommitSHA           string            `json:"commit_sha,omitempty"`
	Name                string            `json:"name"`
	Kind                int32             `json:"kind"`
	StatusCode          int32             `json:"status_code"`
	StartTime           time.Time         `json:"start_time"`
	EndTime             time.Time         `json:"end_time"`
	DurationNS          int64             `json:"duration_ns"`
	Attributes          map[string]string `json:"attributes,omitempty"`
	SnapshotID          string            `json:"snapshot_id,omitempty"`
	SnapshotMatchStatus string            `json:"snapshot_match_status"`
	SymbolKey           string            `json:"symbol_key,omitempty"`
	SymbolMatchStatus   string            `json:"symbol_match_status"`
}

type SpanFilter struct {
	ProjectID   string
	TraceID     string
	ServiceName string
	Limit       int
}

type SpanPage struct {
	Items []SpanView `json:"items"`
	Count int        `json:"count"`
}
