package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
)

type ProjectRepository struct {
	db *pgxpool.Pool
}

func NewProjectRepository(db *pgxpool.Pool) *ProjectRepository {
	return &ProjectRepository{db: db}
}

func (r *ProjectRepository) Create(ctx context.Context, input project.CreateInput) (project.Project, error) {
	const query = `
		INSERT INTO projects (key, name, description, created_by_subject)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, key, name, description, status, created_at, updated_at
	`
	var result project.Project
	err := r.db.QueryRow(ctx, query, input.Key, input.Name, input.Description, input.CreatedBySubject).Scan(
		&result.ID, &result.Key, &result.Name, &result.Description,
		&result.Status, &result.CreatedAt, &result.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return project.Project{}, project.ErrConflict
		}
		return project.Project{}, err
	}
	return result, nil
}

func (r *ProjectRepository) List(ctx context.Context, limit, offset int) ([]project.Project, error) {
	const query = `
		SELECT id::text, key, name, description, status, created_at, updated_at
		FROM projects
		ORDER BY created_at DESC, id
		LIMIT $1 OFFSET $2
	`
	rows, err := r.db.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]project.Project, 0)
	for rows.Next() {
		var item project.Project
		if err := rows.Scan(&item.ID, &item.Key, &item.Name, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *ProjectRepository) GetByID(ctx context.Context, id string) (project.Project, error) {
	const query = `
		SELECT id::text, key, name, description, status, created_at, updated_at
		FROM projects WHERE id = $1
	`
	var result project.Project
	err := r.db.QueryRow(ctx, query, id).Scan(
		&result.ID, &result.Key, &result.Name, &result.Description,
		&result.Status, &result.CreatedAt, &result.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return project.Project{}, project.ErrNotFound
	}
	if err != nil {
		return project.Project{}, err
	}
	return result, nil
}
