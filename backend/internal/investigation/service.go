package investigation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
)

var (
	logIndexPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,254}$`)
	fullCommitPattern = regexp.MustCompile(`^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$`)
	traceIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)
	ErrInvalidInput = errors.New("invalid investigation input")
	ErrNotFound = errors.New("investigation not found")
	ErrProjectNotFound = errors.New("project not found")
	ErrEventStoreUnavailable = errors.New("investigation event store is not configured")
)

type Anchors struct {
	RequestID    string `json:"request_id,omitempty"`
	TraceID      string `json:"trace_id,omitempty"`
	BusinessID   string `json:"business_id,omitempty"`
	Service      string `json:"service,omitempty"`
	Environment  string `json:"environment,omitempty"`
	DeploymentID string `json:"deployment_id,omitempty"`
	OccurredAt   string `json:"occurred_at,omitempty"`
	Expected     string `json:"expected,omitempty"`
	Actual       string `json:"actual,omitempty"`
	LogIndex     string `json:"log_index,omitempty"`
	LogFrom      string `json:"log_from,omitempty"`
	LogTo        string `json:"log_to,omitempty"`
	RepositoryID string `json:"repository_id,omitempty"`
	CommitSHA    string `json:"commit_sha,omitempty"`
	SymbolKey    string `json:"symbol_key,omitempty"`
}

type Budget struct {
	MaxQueries  int `json:"max_queries"`
	MaxTokens   int `json:"max_tokens"`
	MaxDurationSeconds int `json:"max_duration_seconds"`
}

type CreateInput struct {
	RequestID       string
	ProjectID       string
	Title           string
	ProblemStatement string
	Anchors         Anchors
	Budget          Budget
}

type Investigation struct {
	ID               string          `json:"id"`
	ProjectID        string          `json:"project_id"`
	Title            string          `json:"title"`
	ProblemStatement string          `json:"problem_statement"`
	Status           string          `json:"status"`
	InputAnchors     json.RawMessage `json:"input_anchors"`
	Budget           json.RawMessage `json:"budget"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type Repository interface {
	Create(ctx context.Context, input CreateInput, anchorsJSON, budgetJSON []byte) (Investigation, error)
	GetByID(ctx context.Context, id string) (Investigation, error)
}

type EventRepository interface {
	List(ctx context.Context, investigationID string, after int64, limit int) (investigationevent.Page, error)
}

type Service struct {
	repository Repository
	events EventRepository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// NewServiceWithEvents enables the read-only audit timeline.
func NewServiceWithEvents(repository Repository, events EventRepository) *Service {
	return &Service{repository: repository, events: events}
}

func (s *Service) EventsEnabled() bool {
	return s != nil && s.events != nil
}

func (s *Service) ListEvents(ctx context.Context, id string, after int64, limit int) (investigationevent.Page, error) {
	if s == nil || s.repository == nil {
		return investigationevent.Page{}, errors.New("investigation repository is not configured")
	}
	if !isUUID(strings.TrimSpace(id)) {
		return investigationevent.Page{}, ErrNotFound
	}
	if s.events == nil {
		return investigationevent.Page{}, ErrEventStoreUnavailable
	}
	if after < 0 || limit < 1 || limit > 100 {
		return investigationevent.Page{}, ErrInvalidInput
	}
	return s.events.List(ctx, strings.TrimSpace(id), after, limit)
}

func (s *Service) Create(ctx context.Context, input CreateInput) (Investigation, error) {
	if s == nil || s.repository == nil {
		return Investigation{}, errors.New("investigation repository is not configured")
	}
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Title = strings.TrimSpace(input.Title)
	input.ProblemStatement = strings.TrimSpace(input.ProblemStatement)
	if !isUUID(input.ProjectID) || input.Title == "" || len(input.Title) > 200 ||
		len(input.ProblemStatement) < 8 || len(input.ProblemStatement) > 12000 {
		return Investigation{}, ErrInvalidInput
	}

	input.Anchors = normalizeAnchors(input.Anchors)
	if err := validateAnchors(input.Anchors); err != nil {
		return Investigation{}, err
	}
	input.Budget = normalizeBudget(input.Budget)
	if err := input.Budget.validate(); err != nil {
		return Investigation{}, err
	}
	anchorsJSON, err := json.Marshal(input.Anchors)
	if err != nil { return Investigation{}, fmt.Errorf("encode investigation anchors: %w", err) }
	budgetJSON, err := json.Marshal(input.Budget)
	if err != nil { return Investigation{}, fmt.Errorf("encode investigation budget: %w", err) }
	return s.repository.Create(ctx, input, anchorsJSON, budgetJSON)
}

func (s *Service) GetByID(ctx context.Context, id string) (Investigation, error) {
	if s == nil || s.repository == nil { return Investigation{}, errors.New("investigation repository is not configured") }
	if !isUUID(strings.TrimSpace(id)) { return Investigation{}, ErrNotFound }
	return s.repository.GetByID(ctx, strings.TrimSpace(id))
}

func normalizeAnchors(a Anchors) Anchors {
	a.RequestID = strings.TrimSpace(a.RequestID)
	a.TraceID = strings.TrimSpace(a.TraceID)
	a.BusinessID = strings.TrimSpace(a.BusinessID)
	a.Service = strings.TrimSpace(a.Service)
	a.Environment = strings.TrimSpace(a.Environment)
	a.DeploymentID = strings.TrimSpace(a.DeploymentID)
	a.OccurredAt = strings.TrimSpace(a.OccurredAt)
	a.LogIndex = strings.TrimSpace(a.LogIndex)
	a.LogFrom = strings.TrimSpace(a.LogFrom)
	a.LogTo = strings.TrimSpace(a.LogTo)
	a.RepositoryID = strings.TrimSpace(a.RepositoryID)
	a.CommitSHA = strings.ToLower(strings.TrimSpace(a.CommitSHA))
	a.SymbolKey = strings.TrimSpace(a.SymbolKey)
	a.Expected = strings.TrimSpace(a.Expected)
	a.Actual = strings.TrimSpace(a.Actual)
	return a
}

// ValidateAnchors applies the same strict rules to persisted anchors before a run.
func ValidateAnchors(a Anchors) error {
	return validateAnchors(normalizeAnchors(a))
}

func validateAnchors(a Anchors) error {
	values := map[string]string{
		"request_id": a.RequestID, "trace_id": a.TraceID, "business_id": a.BusinessID,
		"service": a.Service, "environment": a.Environment, "deployment_id": a.DeploymentID,
		"log_index": a.LogIndex, "repository_id": a.RepositoryID,
		"commit_sha": a.CommitSHA, "symbol_key": a.SymbolKey,
	}
	for key, value := range values {
		if len(value) > 256 {
			return fmt.Errorf("%w: %s exceeds 256 characters", ErrInvalidInput, key)
		}
	}
	if len(a.Expected) > 4000 || len(a.Actual) > 4000 {
		return fmt.Errorf("%w: expected/actual description exceeds 4000 characters", ErrInvalidInput)
	}
	if a.TraceID != "" && (!traceIDPattern.MatchString(a.TraceID) || strings.Trim(a.TraceID, "0") == "") {
		return fmt.Errorf("%w: trace_id must be a non-zero 32-character hexadecimal value", ErrInvalidInput)
	}
	if a.CommitSHA != "" && !fullCommitPattern.MatchString(a.CommitSHA) {
		return fmt.Errorf("%w: commit_sha must be a full 40- or 64-character hexadecimal value", ErrInvalidInput)
	}
	if a.OccurredAt != "" {
		if _, err := time.Parse(time.RFC3339, a.OccurredAt); err != nil {
			return fmt.Errorf("%w: occurred_at must be RFC3339", ErrInvalidInput)
		}
	}
	logScopeProvided := a.LogIndex != "" || a.LogFrom != "" || a.LogTo != ""
	if logScopeProvided {
		hasCorrelationAnchor := a.RequestID != "" || a.TraceID != "" || a.BusinessID != "" ||
			a.Service != "" || a.CommitSHA != "" || a.DeploymentID != "" || a.Environment != ""
		if !hasCorrelationAnchor {
			return fmt.Errorf("%w: log search requires at least one correlation anchor", ErrInvalidInput)
		}
		if !logIndexPattern.MatchString(a.LogIndex) || a.LogFrom == "" || a.LogTo == "" {
			return fmt.Errorf("%w: log_index, log_from and log_to must be supplied together using one concrete index and an explicit time window", ErrInvalidInput)
		}
		from, fromErr := time.Parse(time.RFC3339Nano, a.LogFrom)
		to, toErr := time.Parse(time.RFC3339Nano, a.LogTo)
		if fromErr != nil || toErr != nil || !from.Before(to) ||
			to.Sub(from) > 7*24*time.Hour || to.After(time.Now().Add(time.Minute)) {
			return fmt.Errorf("%w: log time window must be RFC3339, positive, at most seven days and not in the future", ErrInvalidInput)
		}
	}
	codeScopeProvided := a.RepositoryID != "" || a.SymbolKey != ""
	if codeScopeProvided {
		if !isUUID(a.RepositoryID) || !fullCommitPattern.MatchString(a.CommitSHA) || a.SymbolKey == "" {
			return fmt.Errorf("%w: repository_id, full commit_sha and exact symbol_key must be supplied together", ErrInvalidInput)
		}
	}
	return nil
}

func normalizeBudget(b Budget) Budget {
	if b.MaxQueries == 0 { b.MaxQueries = 20 }
	if b.MaxTokens == 0 { b.MaxTokens = 30000 }
	if b.MaxDurationSeconds == 0 { b.MaxDurationSeconds = 600 }
	return b
}

func (b Budget) validate() error {
	if b.MaxQueries < 1 || b.MaxQueries > 100 ||
		b.MaxTokens < 1000 || b.MaxTokens > 200000 ||
		b.MaxDurationSeconds < 30 || b.MaxDurationSeconds > 1800 {
		return fmt.Errorf("%w: budget exceeds permitted limits", ErrInvalidInput)
	}
	return nil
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
