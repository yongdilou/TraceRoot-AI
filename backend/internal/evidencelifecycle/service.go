package evidencelifecycle

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrNotFound          = errors.New("evidence not found")
	ErrInvalidInput      = errors.New("invalid evidence lifecycle input")
	ErrInvalidTransition = errors.New("invalid evidence lifecycle transition")
	ErrUnavailable       = errors.New("evidence lifecycle repository is not configured")
)

type Status string

const (
	StatusActive      Status = "ACTIVE"
	StatusStale       Status = "STALE"
	StatusExpired     Status = "EXPIRED"
	StatusUnavailable Status = "UNAVAILABLE"
	StatusInvalidated Status = "INVALIDATED"
)

type Event struct {
	ID                string `json:"id"`
	EvidenceID        string `json:"evidence_id"`
	SequenceNo        int64  `json:"sequence_no"`
	EventType         string `json:"event_type"`
	FromStatus        Status `json:"from_status"`
	ToStatus          Status `json:"to_status"`
	Reason            string `json:"reason"`
	ActorType         string `json:"actor_type"`
	ActorID           string `json:"actor_id"`
	OccurredAt        string `json:"occurred_at"`
	RequestID         string `json:"request_id,omitempty"`
	PreviousEventHash string `json:"previous_event_hash,omitempty"`
	EventHash         string `json:"event_hash"`
}

type Page struct {
	Items     []Event `json:"items"`
	After     int64   `json:"after"`
	NextAfter int64   `json:"next_after,omitempty"`
	HasMore   bool    `json:"has_more"`
}

type TransitionInput struct {
	ProjectID  string
	EvidenceID string
	ToStatus   Status
	Reason     string
	RequestID  string
}

type Repository interface {
	Transition(ctx context.Context, input TransitionInput) (Event, error)
	ListEvents(ctx context.Context, projectID, evidenceID string, after int64, limit int) (Page, error)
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

func (s *Service) Transition(ctx context.Context, input TransitionInput) (Event, error) {
	if s == nil || s.repository == nil {
		return Event{}, ErrUnavailable
	}
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	input.Reason = strings.TrimSpace(input.Reason)
	input.ToStatus = Status(strings.ToUpper(strings.TrimSpace(string(input.ToStatus))))
	if !isUUID(input.ProjectID) || !isUUID(input.EvidenceID) ||
		!validTarget(input.ToStatus) || len(input.Reason) < 10 || len(input.Reason) > 2000 {
		return Event{}, ErrInvalidInput
	}
	return s.repository.Transition(ctx, input)
}

func (s *Service) ListEvents(ctx context.Context, projectID, evidenceID string, after int64, limit int) (Page, error) {
	if s == nil || s.repository == nil {
		return Page{}, ErrUnavailable
	}
	projectID = strings.TrimSpace(projectID)
	evidenceID = strings.TrimSpace(evidenceID)
	if !isUUID(projectID) || !isUUID(evidenceID) || after < 0 || limit < 1 || limit > 100 {
		return Page{}, ErrInvalidInput
	}
	return s.repository.ListEvents(ctx, projectID, evidenceID, after, limit)
}

func validTarget(status Status) bool {
	switch status {
	case StatusStale, StatusExpired, StatusUnavailable, StatusInvalidated:
		return true
	default:
		return false
	}
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				return false
			}
		}
	}
	return true
}
