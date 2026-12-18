package project

import "context"

type Repository interface {
	Create(ctx context.Context, input CreateInput) (Project, error)
	List(ctx context.Context, limit, offset int) ([]Project, error)
	GetByID(ctx context.Context, id string) (Project, error)
}
