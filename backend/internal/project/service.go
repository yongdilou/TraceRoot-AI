package project

import "context"

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (Project, error) {
	normalized, err := input.NormalizeAndValidate()
	if err != nil {
		return Project{}, err
	}
	return s.repository.Create(ctx, normalized)
}

func (s *Service) List(ctx context.Context, limit, offset int) ([]Project, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, ErrInvalid
	}
	return s.repository.List(ctx, limit, offset)
}

func (s *Service) GetByID(ctx context.Context, id string) (Project, error) {
	if !isUUID(id) {
		return Project{}, ErrNotFound
	}
	return s.repository.GetByID(ctx, id)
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
