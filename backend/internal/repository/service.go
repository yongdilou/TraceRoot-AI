package repository

import "context"

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (Repository, error) {
	if s == nil || s.store == nil {
		return Repository{}, ErrProjectNotFound
	}
	normalized, err := input.NormalizeAndValidate()
	if err != nil {
		return Repository{}, err
	}
	return s.store.Create(ctx, normalized)
}

func (s *Service) ListByProject(ctx context.Context, projectID string, limit, offset int) ([]Repository, error) {
	if s == nil || s.store == nil || !isUUID(projectID) || limit < 1 || limit > 100 || offset < 0 {
		return nil, ErrInvalid
	}
	return s.store.ListByProject(ctx, projectID, limit, offset)
}

func (s *Service) GetByID(ctx context.Context, id string) (Repository, error) {
	if s == nil || s.store == nil || !isUUID(id) {
		return Repository{}, ErrNotFound
	}
	return s.store.GetByID(ctx, id)
}
