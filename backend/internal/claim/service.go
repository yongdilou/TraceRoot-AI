package claim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	claimdomain "github.com/yongdilou/TraceRoot-AI/backend/internal/domain/claim"
)

var (
	ErrInvalidInput      = errors.New("invalid claim input")
	ErrNotFound          = errors.New("claim or conflict not found")
	ErrEvidenceNotFound  = errors.New("evidence not found in project")
	ErrEvidenceInactive = errors.New("inactive evidence cannot be newly linked to a claim")
	ErrInvalidTransition = errors.New("invalid epistemic status transition")
	ErrInsufficientEvidence = errors.New("claim status requires active supporting evidence")
	ErrConflictingEvidence  = errors.New("active supporting and contradicting evidence conflict")
	ErrUnavailable       = errors.New("claim repository is not configured")
	ErrKeyConflict       = errors.New("claim key already exists in project")
	ErrAlreadySuperseded = errors.New("claim already has a successor revision")
	ErrNoRevisionChanges = errors.New("claim revision has no content changes")
)

type ClaimType string
type EvidenceRelation string

const (
	ClaimAsIsBehavior       ClaimType = "AS_IS_BEHAVIOR"
	ClaimBusinessRule       ClaimType = "BUSINESS_RULE"
	ClaimRequirement        ClaimType = "REQUIREMENT"
	ClaimInference          ClaimType = "INFERENCE"
	ClaimAssumption         ClaimType = "ASSUMPTION"
	ClaimGap                ClaimType = "GAP"
	ClaimUnknown            ClaimType = "UNKNOWN"
	ClaimConstraint         ClaimType = "CONSTRAINT"
)

const (
	RelationSupports       EvidenceRelation = "SUPPORTS"
	RelationContradicts    EvidenceRelation = "CONTRADICTS"
	RelationQualifies      EvidenceRelation = "QUALIFIES"
	RelationContextualizes EvidenceRelation = "CONTEXTUALIZES"
	RelationDerivedFrom    EvidenceRelation = "DERIVED_FROM"
)

type Claim struct {
	ID              string                        `json:"id"`
	ProjectID       string                        `json:"project_id"`
	Key             string                        `json:"claim_key"`
	Type            ClaimType                     `json:"claim_type"`
	Statement       string                        `json:"statement"`
	Scope           json.RawMessage               `json:"scope"`
	Conditions      json.RawMessage               `json:"conditions"`
	EpistemicStatus claimdomain.EpistemicStatus   `json:"epistemic_status"`
	ApprovalStatus  claimdomain.ApprovalStatus    `json:"approval_status"`
	ValidationStatus claimdomain.ValidationStatus `json:"validation_status"`
	Revision        int                           `json:"revision"`
	SupersedesClaimID string                     `json:"supersedes_claim_id,omitempty"`
	CreatedAt       string                        `json:"created_at"`
	UpdatedAt       string                        `json:"updated_at"`
	Evidence        []ClaimEvidence               `json:"evidence,omitempty"`
}

type ClaimEvidence struct {
	ClaimID        string           `json:"claim_id"`
	EvidenceID     string           `json:"evidence_id"`
	RelationType   EvidenceRelation `json:"relation_type"`
	Rationale      string           `json:"rationale"`
	EvidenceType   string           `json:"evidence_type"`
	ContentHash    string           `json:"content_hash"`
	LifecycleStatus string          `json:"lifecycle_status"`
	TaintLabels    []string         `json:"taint_labels"`
	CreatedAt      string           `json:"created_at"`
}

type Conflict struct {
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	Type        string `json:"conflict_type"`
	Status      string `json:"status"`
	LeftClaimID string `json:"left_claim_id"`
	RightClaimID string `json:"right_claim_id"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
}

type Event struct {
	ID                string `json:"id"`
	ClaimID           string `json:"claim_id"`
	SequenceNo        int64  `json:"sequence_no"`
	EventType         string `json:"event_type"`
	ActorType         string `json:"actor_type"`
	ActorID           string `json:"actor_id"`
	Payload           json.RawMessage `json:"payload"`
	OccurredAt        string `json:"occurred_at"`
	RequestID         string `json:"request_id,omitempty"`
	PreviousEventHash string `json:"previous_event_hash,omitempty"`
	EventHash         string `json:"event_hash"`
}

type EventPage struct {
	Items     []Event `json:"items"`
	After     int64   `json:"after"`
	NextAfter int64   `json:"next_after,omitempty"`
	HasMore   bool    `json:"has_more"`
}

type CreateInput struct {
	RequestID  string
	ProjectID  string
	Key        string
	Type       ClaimType
	Statement  string
	Scope      json.RawMessage
	Conditions json.RawMessage
}

type RevisionInput struct {
	RequestID    string
	Type         ClaimType
	Statement    string
	Scope        json.RawMessage
	Conditions   json.RawMessage
	ChangeReason string
}

type AttachEvidenceInput struct {
	RequestID    string
	EvidenceID   string
	RelationType EvidenceRelation
	Rationale    string
}

type CreateConflictInput struct {
	RequestID   string
	ProjectID   string
	Type        string
	LeftClaimID string
	RightClaimID string
	Description string
}

type Repository interface {
	Create(ctx context.Context, input CreateInput) (Claim, error)
	CreateRevision(ctx context.Context, claimID string, input RevisionInput) (Claim, error)
	GetByID(ctx context.Context, id string) (Claim, error)
	List(ctx context.Context, projectID string, limit, offset int) ([]Claim, error)
	AttachEvidence(ctx context.Context, claimID string, input AttachEvidenceInput) (ClaimEvidence, error)
	SetEpistemicStatus(ctx context.Context, claimID string, next claimdomain.EpistemicStatus, requestID string) (Claim, error)
	ListEvents(ctx context.Context, claimID string, after int64, limit int) (EventPage, error)
	CreateConflict(ctx context.Context, input CreateConflictInput) (Conflict, error)
	ListConflicts(ctx context.Context, projectID string, limit, offset int) ([]Conflict, error)
}

type Service struct { repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }

func (s *Service) Enabled() bool { return s != nil && s.repository != nil }

func (s *Service) Create(ctx context.Context, input CreateInput) (Claim, error) {
	if !s.Enabled() { return Claim{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Key = strings.ToLower(strings.TrimSpace(input.Key))
	input.Statement = strings.TrimSpace(input.Statement)
	input.Type = ClaimType(strings.ToUpper(strings.TrimSpace(string(input.Type))))
	if !isUUID(input.ProjectID) || !claimKeyPattern.MatchString(input.Key) ||
		!validClaimType(input.Type) || len(input.Statement) < 10 || len(input.Statement) > 10000 {
		return Claim{}, ErrInvalidInput
	}
	scope, err := normalizeJSON(input.Scope, false)
	if err != nil { return Claim{}, fmt.Errorf("%w: scope must be a JSON object", ErrInvalidInput) }
	conditions, err := normalizeJSON(input.Conditions, true)
	if err != nil { return Claim{}, fmt.Errorf("%w: conditions must be a JSON array", ErrInvalidInput) }
	input.Scope, input.Conditions = scope, conditions
	return s.repository.Create(ctx, input)
}

func (s *Service) CreateRevision(ctx context.Context, claimID string, input RevisionInput) (Claim, error) {
	if !s.Enabled() { return Claim{}, ErrUnavailable }
	claimID = strings.TrimSpace(claimID)
	input.ChangeReason = strings.TrimSpace(input.ChangeReason)
	if !isUUID(claimID) || len(input.ChangeReason) < 10 || len(input.ChangeReason) > 2000 {
		return Claim{}, ErrInvalidInput
	}

	changed := false
	if strings.TrimSpace(string(input.Type)) != "" {
		input.Type = ClaimType(strings.ToUpper(strings.TrimSpace(string(input.Type))))
		if !validClaimType(input.Type) { return Claim{}, ErrInvalidInput }
		changed = true
	}
	if input.Statement != "" {
		input.Statement = strings.TrimSpace(input.Statement)
		if len(input.Statement) < 10 || len(input.Statement) > 10000 { return Claim{}, ErrInvalidInput }
		changed = true
	}
	if len(input.Scope) > 0 {
		scope, err := normalizeJSON(input.Scope, false)
		if err != nil { return Claim{}, fmt.Errorf("%w: scope must be a JSON object", ErrInvalidInput) }
		input.Scope = scope
		changed = true
	}
	if len(input.Conditions) > 0 {
		conditions, err := normalizeJSON(input.Conditions, true)
		if err != nil { return Claim{}, fmt.Errorf("%w: conditions must be a JSON array", ErrInvalidInput) }
		input.Conditions = conditions
		changed = true
	}
	if !changed { return Claim{}, ErrNoRevisionChanges }
	return s.repository.CreateRevision(ctx, claimID, input)
}

func (s *Service) GetByID(ctx context.Context, id string) (Claim, error) {
	if !s.Enabled() { return Claim{}, ErrUnavailable }
	id = strings.TrimSpace(id)
	if !isUUID(id) { return Claim{}, ErrNotFound }
	return s.repository.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, projectID string, limit, offset int) ([]Claim, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	projectID = strings.TrimSpace(projectID)
	if !isUUID(projectID) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, ErrInvalidInput
	}
	return s.repository.List(ctx, projectID, limit, offset)
}

func (s *Service) AttachEvidence(ctx context.Context, claimID string, input AttachEvidenceInput) (ClaimEvidence, error) {
	if !s.Enabled() { return ClaimEvidence{}, ErrUnavailable }
	claimID = strings.TrimSpace(claimID)
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	input.RelationType = EvidenceRelation(strings.ToUpper(strings.TrimSpace(string(input.RelationType))))
	input.Rationale = strings.TrimSpace(input.Rationale)
	if !isUUID(claimID) || !isUUID(input.EvidenceID) || !validRelation(input.RelationType) || len(input.Rationale) > 2000 {
		return ClaimEvidence{}, ErrInvalidInput
	}
	return s.repository.AttachEvidence(ctx, claimID, input)
}

func (s *Service) SetEpistemicStatus(ctx context.Context, claimID, rawStatus, requestID string) (Claim, error) {
	if !s.Enabled() { return Claim{}, ErrUnavailable }
	claimID = strings.TrimSpace(claimID)
	status := claimdomain.EpistemicStatus(strings.ToUpper(strings.TrimSpace(rawStatus)))
	state := claimdomain.State{
		Epistemic: status,
		Approval: claimdomain.ApprovalDraft,
		Validation: claimdomain.ValidationNotTested,
	}
	if !isUUID(claimID) || state.Validate() != nil || status == claimdomain.EpistemicSuperseded {
		return Claim{}, ErrInvalidInput
	}
	return s.repository.SetEpistemicStatus(ctx, claimID, status, requestID)
}

func (s *Service) ListEvents(ctx context.Context, claimID string, after int64, limit int) (EventPage, error) {
	if !s.Enabled() { return EventPage{}, ErrUnavailable }
	claimID = strings.TrimSpace(claimID)
	if !isUUID(claimID) || after < 0 || limit < 1 || limit > 100 {
		return EventPage{}, ErrInvalidInput
	}
	return s.repository.ListEvents(ctx, claimID, after, limit)
}

func (s *Service) CreateConflict(ctx context.Context, input CreateConflictInput) (Conflict, error) {
	if !s.Enabled() { return Conflict{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.LeftClaimID = strings.TrimSpace(input.LeftClaimID)
	input.RightClaimID = strings.TrimSpace(input.RightClaimID)
	input.Type = strings.ToUpper(strings.TrimSpace(input.Type))
	input.Description = strings.TrimSpace(input.Description)
	if !isUUID(input.ProjectID) || !isUUID(input.LeftClaimID) || !isUUID(input.RightClaimID) ||
		input.LeftClaimID == input.RightClaimID || !validConflictType(input.Type) ||
		len(input.Description) < 10 || len(input.Description) > 4000 {
		return Conflict{}, ErrInvalidInput
	}
	return s.repository.CreateConflict(ctx, input)
}

func (s *Service) ListConflicts(ctx context.Context, projectID string, limit, offset int) ([]Conflict, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	projectID = strings.TrimSpace(projectID)
	if !isUUID(projectID) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, ErrInvalidInput
	}
	return s.repository.ListConflicts(ctx, projectID, limit, offset)
}

var claimKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,127}$`)

func validClaimType(value ClaimType) bool {
	switch value {
	case ClaimAsIsBehavior, ClaimBusinessRule, ClaimRequirement, ClaimInference,
		ClaimAssumption, ClaimGap, ClaimUnknown, ClaimConstraint:
		return true
	default: return false
	}
}

func validRelation(value EvidenceRelation) bool {
	switch value {
	case RelationSupports, RelationContradicts, RelationQualifies, RelationContextualizes, RelationDerivedFrom:
		return true
	default: return false
	}
}

func validConflictType(value string) bool {
	switch value {
	case "CLAIM_CONTRADICTION", "IMPLEMENTATION_DRIFT", "VERSION_CONFLICT", "REQUIREMENT_AMBIGUITY", "OTHER":
		return true
	default: return false
	}
}

func normalizeJSON(raw json.RawMessage, wantArray bool) (json.RawMessage, error) {
	if len(raw) == 0 {
		if wantArray { return json.RawMessage("[]"), nil }
		return json.RawMessage("{}"), nil
	}
	if len(raw) > 64<<10 || !json.Valid(raw) { return nil, ErrInvalidInput }
	if wantArray {
		var value []json.RawMessage
		if err := json.Unmarshal(raw, &value); err != nil || value == nil { return nil, ErrInvalidInput }
		return json.Marshal(value)
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil || value == nil { return nil, ErrInvalidInput }
	return json.Marshal(value)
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

func ValidateEvidenceForEpistemicStatus(next claimdomain.EpistemicStatus, supporting, contradicting int) error {
	switch next {
	case claimdomain.EpistemicObserved, claimdomain.EpistemicInferred,
		claimdomain.EpistemicEvidenceSupported:
		if supporting == 0 { return ErrInsufficientEvidence }
		if contradicting > 0 { return ErrConflictingEvidence }
	case claimdomain.EpistemicRefuted:
		if contradicting == 0 { return ErrInsufficientEvidence }
		if supporting > 0 { return ErrConflictingEvidence }
	case claimdomain.EpistemicContested:
		if supporting == 0 || contradicting == 0 { return ErrInsufficientEvidence }
	}
	return nil
}
