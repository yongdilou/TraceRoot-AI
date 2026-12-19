package negativeknowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("negative knowledge repository is unavailable")
	ErrInvalidInput = errors.New("invalid negative knowledge input")
	ErrNotFound = errors.New("negative knowledge record not found")
	ErrAlreadyInvalidated = errors.New("negative knowledge record is already invalidated")
	ErrEvidenceNotFound = errors.New("evidence was not found in the project")
	ErrEvidenceInactive = errors.New("negative knowledge evidence must be active")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Category string

const (
	CategoryExpectedBehavior Category = "EXPECTED_BEHAVIOR"
	CategoryFalsePositive Category = "FALSE_POSITIVE"
	CategoryNotADefect Category = "NOT_A_DEFECT"
	CategoryNotReproducible Category = "NOT_REPRODUCIBLE"
	CategoryAcceptedRisk Category = "ACCEPTED_RISK"
	CategoryInconclusive Category = "INCONCLUSIVE"
	CategoryDuplicate Category = "DUPLICATE"
)

type EvidenceLink struct {
	EvidenceID string `json:"evidence_id"`
	RelationType string `json:"relation_type"`
	Rationale string `json:"rationale"`
	EvidenceType string `json:"evidence_type"`
	ContentHash string `json:"content_hash"`
	LifecycleStatus string `json:"lifecycle_status"`
	TaintLabels []string `json:"taint_labels"`
	Freshness string `json:"freshness"`
}

type Record struct {
	ID string `json:"id"`
	ProjectID string `json:"project_id"`
	Category Category `json:"category"`
	Statement string `json:"statement"`
	Scope json.RawMessage `json:"scope"`
	Conditions json.RawMessage `json:"conditions"`
	Owner string `json:"owner,omitempty"`
	EvidenceIDs []string `json:"evidence_ids"`
	InvalidationConditions []string `json:"invalidation_conditions"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Status string `json:"status"`
	DependencyStatus string `json:"dependency_status"`
	InvalidationReason string `json:"invalidation_reason,omitempty"`
	Evidence []EvidenceLink `json:"evidence"`
	CreatedAt string `json:"created_at"`
}

type Event struct {
	ID string `json:"id"`
	NegativeKnowledgeID string `json:"negative_knowledge_id"`
	SequenceNo int64 `json:"sequence_no"`
	EventType string `json:"event_type"`
	ActorType string `json:"actor_type"`
	ActorID string `json:"actor_id"`
	Payload json.RawMessage `json:"payload"`
	OccurredAt string `json:"occurred_at"`
	RequestID string `json:"request_id,omitempty"`
	PreviousEventHash string `json:"previous_event_hash,omitempty"`
	EventHash string `json:"event_hash"`
}

type Page struct {
	Items []Event `json:"items"`
	After int64 `json:"after"`
	NextAfter int64 `json:"next_after,omitempty"`
	HasMore bool `json:"has_more"`
}

type CreateInput struct {
	RequestID string
	ProjectID string
	Category Category
	Statement string
	Scope json.RawMessage
	Conditions json.RawMessage
	Owner string
	EvidenceIDs []string
	EvidenceRationale string
	ExpiresAt string
	InvalidationConditions []string
}

type InvalidateInput struct {
	RequestID string
	ProjectID string
	RecordID string
	Reason string
}

type Repository interface {
	Create(context.Context, CreateInput) (Record, error)
	Invalidate(context.Context, InvalidateInput) (Event, error)
	List(context.Context, string, int, int) ([]Record, error)
	ListEvents(context.Context, string, string, int64, int) (Page, error)
}

type Service struct { repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }
func (s *Service) Enabled() bool { return s != nil && s.repository != nil }

func (s *Service) Create(ctx context.Context, input CreateInput) (Record, error) {
	if !s.Enabled() { return Record{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Statement = strings.TrimSpace(input.Statement)
	input.Owner = strings.TrimSpace(input.Owner)
	input.EvidenceRationale = strings.TrimSpace(input.EvidenceRationale)
	input.Category = Category(strings.ToUpper(strings.TrimSpace(string(input.Category))))
	if !uuidPattern.MatchString(input.ProjectID) || !validCategory(input.Category) ||
		len(input.Statement) < 10 || len(input.Statement) > 4000 || len(input.Owner) > 160 || len(input.EvidenceRationale) < 10 || len(input.EvidenceRationale) > 2000 {
		return Record{}, ErrInvalidInput
	}
	var err error
	input.Scope, err = normalizeObject(input.Scope, `{}`)
	if err != nil { return Record{}, fmt.Errorf("%w: scope must be a JSON object", ErrInvalidInput) }
	input.Conditions, err = normalizeObject(input.Conditions, `{}`)
	if err != nil { return Record{}, fmt.Errorf("%w: conditions must be a JSON object", ErrInvalidInput) }
	if len(input.EvidenceIDs) < 1 || len(input.EvidenceIDs) > 20 { return Record{}, fmt.Errorf("%w: at least one ACTIVE evidence ID is required (maximum 20)", ErrInvalidInput) }
	seen := make(map[string]struct{}, len(input.EvidenceIDs))
	ids := make([]string, 0, len(input.EvidenceIDs))
	for _, raw := range input.EvidenceIDs {
		id := strings.TrimSpace(raw)
		if !uuidPattern.MatchString(id) { return Record{}, fmt.Errorf("%w: evidence IDs must be UUIDs", ErrInvalidInput) }
		key := strings.ToLower(id)
		if _, ok := seen[key]; ok { continue }
		seen[key] = struct{}{}
		ids = append(ids, id)
	}
	input.EvidenceIDs = ids
	input.InvalidationConditions, err = normalizeList(input.InvalidationConditions, 20, 1000)
	if err != nil { return Record{}, fmt.Errorf("%w: invalidation_conditions: %v", ErrInvalidInput, err) }
	if input.ExpiresAt != "" {
		expires, parseErr := time.Parse(time.RFC3339, input.ExpiresAt)
		if parseErr != nil || !expires.After(time.Now().UTC()) { return Record{}, fmt.Errorf("%w: expires_at must be a future RFC3339 timestamp", ErrInvalidInput) }
		input.ExpiresAt = expires.UTC().Format(time.RFC3339Nano)
	}
	return s.repository.Create(ctx, input)
}

func (s *Service) Invalidate(ctx context.Context, input InvalidateInput) (Event, error) {
	if !s.Enabled() { return Event{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.RecordID = strings.TrimSpace(input.RecordID)
	input.Reason = strings.TrimSpace(input.Reason)
	if !uuidPattern.MatchString(input.ProjectID) || !uuidPattern.MatchString(input.RecordID) || len(input.Reason) < 10 || len(input.Reason) > 2000 {
		return Event{}, ErrInvalidInput
	}
	return s.repository.Invalidate(ctx, input)
}

func (s *Service) List(ctx context.Context, projectID string, limit, offset int) ([]Record, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	projectID = strings.TrimSpace(projectID)
	if !uuidPattern.MatchString(projectID) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 { return nil, ErrInvalidInput }
	return s.repository.List(ctx, projectID, limit, offset)
}

func (s *Service) ListEvents(ctx context.Context, projectID, recordID string, after int64, limit int) (Page, error) {
	if !s.Enabled() { return Page{}, ErrUnavailable }
	projectID, recordID = strings.TrimSpace(projectID), strings.TrimSpace(recordID)
	if !uuidPattern.MatchString(projectID) || !uuidPattern.MatchString(recordID) || after < 0 || limit < 1 || limit > 100 {
		return Page{}, ErrInvalidInput
	}
	return s.repository.ListEvents(ctx, projectID, recordID, after, limit)
}

func validCategory(category Category) bool {
	switch category {
	case CategoryExpectedBehavior, CategoryFalsePositive, CategoryNotADefect, CategoryNotReproducible,
		CategoryAcceptedRisk, CategoryInconclusive, CategoryDuplicate:
		return true
	default:
		return false
	}
}

func normalizeObject(raw json.RawMessage, fallback string) (json.RawMessage, error) {
	if len(raw) == 0 { return json.RawMessage(fallback), nil }
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil || object == nil { return nil, errors.New("expected a JSON object") }
	canonical, err := json.Marshal(object)
	return canonical, err
}

func normalizeList(values []string, maxItems, maxLength int) ([]string, error) {
	if len(values) > maxItems { return nil, errors.New("too many entries") }
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || len(value) > maxLength { return nil, errors.New("entry is empty or too long") }
		if _, ok := seen[value]; ok { continue }
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}
