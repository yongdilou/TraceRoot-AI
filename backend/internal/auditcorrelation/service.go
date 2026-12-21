package auditcorrelation

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalidInput = errors.New("invalid audit correlation query")
	ErrUnavailable  = errors.New("audit correlation repository is not configured")

	projectUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	requestIDPattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

const CorrelationSemanticsRequestIDMatchOnly = "REQUEST_ID_MATCH_ONLY"

type Event struct {
	EventID          string    `json:"event_id"`
	Source           string    `json:"source"`
	ResourceType     string    `json:"resource_type"`
	ResourceID       string    `json:"resource_id"`
	EventType        string    `json:"event_type"`
	ActorType        string    `json:"actor_type,omitempty"`
	ActorID          string    `json:"actor_id,omitempty"`
	ActorSubject     string    `json:"actor_subject,omitempty"`
	OccurredAt       time.Time `json:"occurred_at"`
	RequestID        string    `json:"request_id"`
	SequenceNo       int64     `json:"sequence_no,omitempty"`
	PreviousEventHash string   `json:"previous_event_hash,omitempty"`
	EventHash        string    `json:"event_hash,omitempty"`
}

type Page struct {
	Items                 []Event `json:"items"`
	RequestID             string  `json:"request_id"`
	CorrelationSemantics  string  `json:"correlation_semantics"`
	Limit                 int     `json:"limit"`
	Offset                int     `json:"offset"`
	NextOffset            int     `json:"next_offset,omitempty"`
	HasMore               bool    `json:"has_more"`
}

type Repository interface {
	ListByRequestID(ctx context.Context, projectID, requestID string, limit, offset int) (Page, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Enabled() bool {
	return s != nil && s.repository != nil
}

// List returns a metadata-only projection of events sharing an exact request ID.
// It does not assert that the matching events share a cause or transaction.
func (s *Service) List(ctx context.Context, projectID, requestID string, limit, offset int) (Page, error) {
	if !s.Enabled() {
		return Page{}, ErrUnavailable
	}
	projectID = strings.TrimSpace(projectID)
	if !projectUUIDPattern.MatchString(projectID) ||
		!requestIDPattern.MatchString(requestID) ||
		limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return Page{}, ErrInvalidInput
	}
	page, err := s.repository.ListByRequestID(ctx, projectID, requestID, limit, offset)
	if err != nil {
		return Page{}, err
	}
	if page.Items == nil {
		page.Items = []Event{}
	}
	page.RequestID = requestID
	page.CorrelationSemantics = CorrelationSemanticsRequestIDMatchOnly
	page.Limit = limit
	page.Offset = offset
	if page.HasMore {
		page.NextOffset = offset + len(page.Items)
	}
	return page, nil
}
