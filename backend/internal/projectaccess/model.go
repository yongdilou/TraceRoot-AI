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

type Membership struct {
	ProjectID string    `json:"project_id"`
	Subject   string    `json:"subject"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	CreatedBy string    `json:"created_by_subject"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Store interface {
	GetProjectRole(context.Context, string, string) (string, error)
	ResolveResourceProjectID(context.Context, string, string) (string, error)
	ListProjectMembers(context.Context, string) ([]Membership, error)
	UpsertProjectMember(context.Context, string, string, string, string) (Membership, error)
	RevokeProjectMember(context.Context, string, string, string) error
}
