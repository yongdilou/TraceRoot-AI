package repository

import "context"

type Store interface {
	Create(ctx context.Context, input CreateInput) (Repository, error)
	ListByProject(ctx context.Context, projectID string, limit, offset int) ([]Repository, error)
	GetByID(ctx context.Context, id string) (Repository, error)
}
