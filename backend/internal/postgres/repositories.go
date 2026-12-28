package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

type RepositoryRepository struct {
	db *pgxpool.Pool
}

func NewRepositoryRepository(db *pgxpool.Pool) *RepositoryRepository {
	return &RepositoryRepository{db: db}
}

const repositoryColumns = `id::text, project_id::text, name, remote_ref, default_branch, access_mode, created_at`

func (r *RepositoryRepository) Create(ctx context.Context, input repository.CreateInput) (repository.Repository, error) {
	query := `
		INSERT INTO repositories (project_id, name, remote_ref, default_branch, access_mode)
		VALUES ($1, $2, $3, $4, 'READ_ONLY')
		RETURNING ` + repositoryColumns
	var result repository.Repository
	err := r.db.QueryRow(ctx, query,
		input.ProjectID, input.Name, input.RemoteURL, input.DefaultBranch,
	).Scan(
		&result.ID, &result.ProjectID, &result.Name, &result.RemoteURL,
		&result.DefaultBranch, &result.AccessMode, &result.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return repository.Repository{}, repository.ErrConflict
			case "23503":
				return repository.Repository{}, repository.ErrProjectNotFound
			}
		}
		return repository.Repository{}, err
	}
	return result, nil
}

func (r *RepositoryRepository) ListByProject(ctx context.Context, projectID string, limit, offset int) ([]repository.Repository, error) {
	query := `
		SELECT ` + repositoryColumns + `
		FROM repositories
		WHERE project_id = $1
		ORDER BY created_at DESC, id
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.Query(ctx, query, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]repository.Repository, 0)
	for rows.Next() {
		var item repository.Repository
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.Name, &item.RemoteURL,
			&item.DefaultBranch, &item.AccessMode, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RepositoryRepository) GetByID(ctx context.Context, id string) (repository.Repository, error) {
	query := `SELECT ` + repositoryColumns + ` FROM repositories WHERE id = $1`
	var result repository.Repository
	err := r.db.QueryRow(ctx, query, id).Scan(
		&result.ID, &result.ProjectID, &result.Name, &result.RemoteURL,
		&result.DefaultBranch, &result.AccessMode, &result.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Repository{}, repository.ErrNotFound
	}
	if err != nil {
		return repository.Repository{}, err
	}
	return result, nil
}
