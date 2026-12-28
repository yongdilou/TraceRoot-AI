package runtimetrace

import (
	"strings"
	"time"
)

const (
	MaxPayloadBytes = 5 << 20
	MaxSpansPerBatch = 500
)

// CanonicalHTTPRoute normalizes OpenTelemetry route templates and Gin path
// parameters to the same representation. It intentionally rejects URL paths,
// query strings, fragments and malformed wildcard segments.
func CanonicalHTTPRoute(path string) (string, bool) {
	if path == "" || len(path) > 512 || strings.TrimSpace(path) != path ||
		!strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#") ||
		strings.Contains(path, "//") {
		return "", false
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		switch {
		case strings.HasPrefix(segment, ":"):
			name := strings.TrimPrefix(segment, ":")
			if !validRouteParameter(name) {
				return "", false
			}
			segments[i] = "{" + name + "}"
		case strings.HasPrefix(segment, "*"):
			name := strings.TrimPrefix(segment, "*")
			if i != len(segments)-1 || !validRouteParameter(name) {
				return "", false
			}
			segments[i] = "{" + name + "}"
		case strings.HasPrefix(segment, "{") || strings.HasSuffix(segment, "}"):
			if len(segment) < 3 || segment[0] != '{' || segment[len(segment)-1] != '}' ||
				!validRouteParameter(segment[1:len(segment)-1]) {
				return "", false
			}
		case strings.ContainsAny(segment, "{}*"):
			return "", false
		}
	}
	return strings.Join(segments, "/"), true
}

func validRouteParameter(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' ||
			(i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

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
	SymbolKind          string            `json:"symbol_kind,omitempty"`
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
