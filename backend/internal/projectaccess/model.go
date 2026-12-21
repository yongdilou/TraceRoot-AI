package projectaccess

import (
	"context"
	"errors"
	"time"
)

var (
	ErrMembershipNotFound = errors.New("project membership was not found")
	ErrMembershipForbidden = errors.New("project membership operation is not permitted")
	ErrResourceNotFound = errors.New("project resource was not found")
	ErrMembershipInvalid = errors.New("invalid project membership input")
)

type ProjectSummary struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Membership struct {
	ProjectID string    `json:"project_id"`
	Subject   string    `json:"subject"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedBy string    `json:"created_by_subject"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// MembershipEvent is an immutable audit fact for one project membership transition.
type MembershipEvent struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	Subject       string    `json:"subject"`
	EventType     string    `json:"event_type"`
	PreviousRole  string    `json:"previous_role,omitempty"`
	NewRole       string    `json:"new_role,omitempty"`
	PreviousStatus string   `json:"previous_status,omitempty"`
	NewStatus     string    `json:"new_status,omitempty"`
	ActorSubject  string    `json:"actor_subject"`
	RequestID     string    `json:"request_id,omitempty"`
	OccurredAt    time.Time `json:"occurred_at"`
}

type Store interface {
	GetProjectRole(context.Context, string, string) (string, error)
	ResolveResourceProjectID(context.Context, string, string) (string, error)
	ListProjectsForSubject(context.Context, string, int, int) ([]ProjectSummary, error)
	ListProjectMembers(context.Context, string) ([]Membership, error)
	ListProjectMembershipEvents(context.Context, string, string, int) ([]MembershipEvent, error)
	UpsertProjectMember(context.Context, string, string, string, string, string, string) (Membership, error)
	RevokeProjectMember(context.Context, string, string, string, string, string) error
}
