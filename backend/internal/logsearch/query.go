package logsearch

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var ErrInvalidSearch = errors.New("invalid log search request")

var (
	indexNamePattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,254}$")
	fieldNamePattern = regexp.MustCompile("^[a-zA-Z0-9_@.-]{1,256}$")
	fullCommitPattern = regexp.MustCompile("^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$")
)

type SearchInput struct {
	ProjectID  string `json:"project_id"`
	Index      string `json:"index"`
	From       string `json:"from"`
	To         string `json:"to"`
	RequestID    string `json:"request_id,omitempty"`
	TraceID      string `json:"trace_id,omitempty"`
	BusinessID   string `json:"business_id,omitempty"`
	Service      string `json:"service,omitempty"`
	CommitSHA    string `json:"commit_sha,omitempty"`
	DeploymentID string `json:"deployment_id,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

type FieldNames struct {
	Timestamp  string
	RequestID    string
	TraceID      string
	BusinessID   string
	Service      string
	CommitSHA    string
	DeploymentID string
	Environment  string
}

type NormalizedSearch struct {
	SearchInput
	FromTime time.Time
	ToTime   time.Time
}

func DefaultFieldNames() FieldNames {
	return FieldNames{
		Timestamp: "@timestamp",
		RequestID: "request_id.keyword",
		TraceID: "trace_id.keyword",
		BusinessID: "business_id.keyword",
		Service: "service.keyword",
		CommitSHA: "git_commit_sha.keyword",
		DeploymentID: "deployment_id.keyword",
		Environment: "environment.keyword",
	}
}

func Normalize(in SearchInput) (NormalizedSearch, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Index = strings.TrimSpace(in.Index)
	in.RequestID = strings.TrimSpace(in.RequestID)
	in.TraceID = strings.TrimSpace(in.TraceID)
	in.BusinessID = strings.TrimSpace(in.BusinessID)
	in.Service = strings.TrimSpace(in.Service)
	in.CommitSHA = strings.ToLower(strings.TrimSpace(in.CommitSHA))
	in.DeploymentID = strings.TrimSpace(in.DeploymentID)
	in.Environment = strings.TrimSpace(in.Environment)

	if !isUUID(in.ProjectID) || !indexNamePattern.MatchString(in.Index) {
		return NormalizedSearch{}, fmt.Errorf("%w: project_id and a concrete lowercase index name are required", ErrInvalidSearch)
	}
	from, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(in.From))
	if err != nil {
		return NormalizedSearch{}, fmt.Errorf("%w: from must be RFC3339", ErrInvalidSearch)
	}
	to, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(in.To))
	if err != nil {
		return NormalizedSearch{}, fmt.Errorf("%w: to must be RFC3339", ErrInvalidSearch)
	}
	if !from.Before(to) || to.Sub(from) > 7*24*time.Hour || to.After(time.Now().Add(time.Minute)) {
		return NormalizedSearch{}, fmt.Errorf("%w: time range must be positive, at most seven days, and not in the future", ErrInvalidSearch)
	}
	if in.RequestID == "" && in.TraceID == "" && in.BusinessID == "" && in.Service == "" &&
		in.CommitSHA == "" && in.DeploymentID == "" && in.Environment == "" {
		return NormalizedSearch{}, fmt.Errorf("%w: provide at least one correlation anchor", ErrInvalidSearch)
	}
	if in.CommitSHA != "" && !fullCommitPattern.MatchString(in.CommitSHA) {
		return NormalizedSearch{}, fmt.Errorf("%w: commit_sha must be a full hexadecimal commit SHA", ErrInvalidSearch)
	}
	for name, value := range map[string]string{
		"request_id": in.RequestID, "trace_id": in.TraceID,
		"business_id": in.BusinessID, "service": in.Service,
		"deployment_id": in.DeploymentID, "environment": in.Environment,
	} {
		if len(value) > 256 {
			return NormalizedSearch{}, fmt.Errorf("%w: %s is too long", ErrInvalidSearch, name)
		}
	}
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Limit < 1 || in.Limit > 100 {
		return NormalizedSearch{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidSearch)
	}
	in.From = from.UTC().Format(time.RFC3339Nano)
	in.To = to.UTC().Format(time.RFC3339Nano)
	return NormalizedSearch{SearchInput: in, FromTime: from.UTC(), ToTime: to.UTC()}, nil
}

func BuildQuery(in NormalizedSearch, fields FieldNames) ([]byte, error) {
	defaults := DefaultFieldNames()
	if fields.Timestamp == "" { fields.Timestamp = defaults.Timestamp }
	if fields.RequestID == "" { fields.RequestID = defaults.RequestID }
	if fields.TraceID == "" { fields.TraceID = defaults.TraceID }
	if fields.BusinessID == "" { fields.BusinessID = defaults.BusinessID }
	if fields.Service == "" { fields.Service = defaults.Service }
	if fields.CommitSHA == "" { fields.CommitSHA = defaults.CommitSHA }
	if fields.DeploymentID == "" { fields.DeploymentID = defaults.DeploymentID }
	if fields.Environment == "" { fields.Environment = defaults.Environment }

	for _, name := range []string{fields.Timestamp, fields.RequestID, fields.TraceID, fields.BusinessID, fields.Service, fields.CommitSHA, fields.DeploymentID, fields.Environment} {
		if !fieldNamePattern.MatchString(name) {
			return nil, fmt.Errorf("%w: invalid configured Elasticsearch field name", ErrInvalidSearch)
		}
	}

	filters := []any{
		map[string]any{"range": map[string]any{
			fields.Timestamp: map[string]any{"gte": in.From, "lte": in.To},
		}},
	}
	if in.RequestID != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.RequestID: in.RequestID}})
	}
	if in.TraceID != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.TraceID: in.TraceID}})
	}
	if in.BusinessID != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.BusinessID: in.BusinessID}})
	}
	if in.Service != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.Service: in.Service}})
	}
	if in.CommitSHA != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.CommitSHA: in.CommitSHA}})
	}
	if in.DeploymentID != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.DeploymentID: in.DeploymentID}})
	}
	if in.Environment != "" {
		filters = append(filters, map[string]any{"term": map[string]any{fields.Environment: in.Environment}})
	}
	query := map[string]any{
		"size": in.Limit,
		"track_total_hits": true,
		"sort": []any{map[string]any{fields.Timestamp: map[string]any{"order": "asc"}}},
		"query": map[string]any{"bool": map[string]any{"filter": filters}},
	}
	body, err := json.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("encode search query: %w", err)
	}
	return body, nil
}

func isUUID(value string) bool {
	if len(value) != 36 { return false }
	for i, r := range value {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' { return false }
		default:
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) { return false }
		}
	}
	return true
}
