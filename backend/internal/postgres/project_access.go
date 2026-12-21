package postgres

import (
	"context"
	"errors"
	"regexp"
	"strings" 

	"github.com/jackc/pgx/v5"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/projectaccess"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrProjectMembershipNotFound = projectaccess.ErrMembershipNotFound
	ErrProjectMembershipForbidden = projectaccess.ErrMembershipForbidden
	ErrProjectResourceNotFound = projectaccess.ErrResourceNotFound
	ErrProjectMembershipInvalid = projectaccess.ErrMembershipInvalid
	projectAccessUUIDPattern = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
)

type ProjectMembership = projectaccess.Membership
type ProjectAccessRepository struct {
	db *pgxpool.Pool
}

func NewProjectAccessRepository(db *pgxpool.Pool) *ProjectAccessRepository {
	return &ProjectAccessRepository{db: db}
}

func (r *ProjectAccessRepository) GetProjectRole(ctx context.Context, projectID, subject string) (string, error) {
	if r == nil || r.db == nil {
		return "", errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(projectID) || !validMembershipSubject(subject) {
		return "", ErrProjectMembershipNotFound
	}
	var role string
	err := r.db.QueryRow(ctx, `
		SELECT role FROM project_memberships
		WHERE project_id = $1 AND subject = $2 AND status = 'ACTIVE'
	`, projectID, subject).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrProjectMembershipNotFound
	}
	return role, err
}

func (r *ProjectAccessRepository) ResolveResourceProjectID(ctx context.Context, resourceType, resourceID string) (string, error) {
	if r == nil || r.db == nil {
		return "", errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(resourceID) {
		return "", ErrProjectResourceNotFound
	}
	var query string
	switch resourceType {
	case "repository":
		query = "SELECT project_id::text FROM repositories WHERE id = $1"
	case "investigation":
		query = "SELECT project_id::text FROM investigations WHERE id = $1"
	case "claim":
		query = "SELECT project_id::text FROM claims WHERE id = $1"
	default:
		return "", ErrProjectResourceNotFound
	}
	var projectID string
	err := r.db.QueryRow(ctx, query, resourceID).Scan(&projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrProjectResourceNotFound
	}
	return projectID, err
}

func (r *ProjectAccessRepository) ListProjectsForSubject(ctx context.Context, subject string, limit, offset int) ([]projectaccess.ProjectSummary, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("project access repository is not configured")
	}
	if !validMembershipSubject(subject) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, ErrProjectMembershipInvalid
	}
	rows, err := r.db.Query(ctx, `
		SELECT p.id::text, p.key, p.name, p.description, p.status, p.created_at, p.updated_at
		FROM projects p
		JOIN project_memberships m ON m.project_id = p.id
		WHERE m.subject = $1 AND m.status = 'ACTIVE'
		ORDER BY p.created_at DESC, p.id
		LIMIT $2 OFFSET $3
	`, subject, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]projectaccess.ProjectSummary, 0)
	for rows.Next() {
		var item projectaccess.ProjectSummary
		if err := rows.Scan(&item.ID, &item.Key, &item.Name, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ProjectAccessRepository) ListProjectMembers(ctx context.Context, projectID string) ([]ProjectMembership, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(projectID) {
		return nil, ErrProjectMembershipInvalid
	}
	rows, err := r.db.Query(ctx, `
		SELECT project_id::text, subject, role, status, created_by_subject, created_at, updated_at
		FROM project_memberships
		WHERE project_id = $1
		ORDER BY role, subject
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ProjectMembership, 0)
	for rows.Next() {
		var item ProjectMembership
		if err := rows.Scan(
			&item.ProjectID, &item.Subject, &item.Role, &item.Status,
			&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// ListProjectMembershipEvents returns the immutable audit history for one member.
func (r *ProjectAccessRepository) ListProjectMembershipEvents(
	ctx context.Context, projectID, subject string, limit int,
) ([]projectaccess.MembershipEvent, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(projectID) ||
		!validMembershipSubject(subject) || limit < 1 || limit > 100 {
		return nil, ErrProjectMembershipInvalid
	}
	rows, err := r.db.Query(ctx, `
		SELECT id::text, project_id::text, subject, event_type,
		       COALESCE(previous_role, ''), COALESCE(new_role, ''),
		       COALESCE(previous_status, ''), COALESCE(new_status, ''),
		       actor_subject, COALESCE(request_id, ''), occurred_at
		FROM project_membership_events
		WHERE project_id = $1 AND subject = $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT $3
	`, projectID, subject, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]projectaccess.MembershipEvent, 0)
	for rows.Next() {
		var item projectaccess.MembershipEvent
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.Subject, &item.EventType,
			&item.PreviousRole, &item.NewRole, &item.PreviousStatus, &item.NewStatus,
			&item.ActorSubject, &item.RequestID, &item.OccurredAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ProjectAccessRepository) UpsertProjectMember(
	ctx context.Context,
	projectID, actorSubject, targetSubject, role, requesterRole, requestID string,
) (ProjectMembership, error) {
	role = strings.ToUpper(strings.TrimSpace(role))
	targetSubject = strings.TrimSpace(targetSubject)
	if r == nil || r.db == nil {
		return ProjectMembership{}, errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(projectID) ||
		!validMembershipSubject(actorSubject) || !validMembershipSubject(targetSubject) ||
		actorSubject == targetSubject || !validMembershipRole(role) || !validAuditRequestID(requestID) {
		return ProjectMembership{}, ErrProjectMembershipInvalid
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ProjectMembership{}, err
	}
	defer tx.Rollback(ctx)

	actorRole := requesterRole
	if actorRole != "SYSTEM_ADMIN" {
		actorRole, err = lockActiveMemberRole(ctx, tx, projectID, actorSubject)
		if err != nil {
			return ProjectMembership{}, err
		}
	}
	if actorRole != "SYSTEM_ADMIN" && actorRole != "OWNER" && actorRole != "ADMIN" {
		return ProjectMembership{}, ErrProjectMembershipForbidden
	}
	if actorRole != "SYSTEM_ADMIN" && actorRole != "OWNER" && (role == "OWNER" || role == "ADMIN") {
		return ProjectMembership{}, ErrProjectMembershipForbidden
	}
	var targetRole string
	targetErr := tx.QueryRow(ctx, `
		SELECT role FROM project_memberships
		WHERE project_id = $1 AND subject = $2
		FOR UPDATE
	`, projectID, targetSubject).Scan(&targetRole)
	if targetErr != nil && !errors.Is(targetErr, pgx.ErrNoRows) {
		return ProjectMembership{}, targetErr
	}
	if (targetRole == "OWNER" || targetRole == "ADMIN") && actorRole != "OWNER" && actorRole != "SYSTEM_ADMIN" {
		return ProjectMembership{}, ErrProjectMembershipForbidden
	}

	if _, err := tx.Exec(ctx, `
		SELECT set_config('traceroot.actor_subject', $1, true),
		       set_config('traceroot.request_id', NULLIF($2, ''), true)
	`, actorSubject, requestID); err != nil {
		return ProjectMembership{}, err
	}
	var item ProjectMembership
	err = tx.QueryRow(ctx, `
		INSERT INTO project_memberships (
			project_id, subject, role, status, created_by_subject
		) VALUES ($1, $2, $3, 'ACTIVE', $4)
		ON CONFLICT (project_id, subject) DO UPDATE
		SET role = EXCLUDED.role, status = 'ACTIVE', updated_at = now()
		RETURNING project_id::text, subject, role, status, created_by_subject, created_at, updated_at
	`, projectID, targetSubject, role, actorSubject).Scan(
		&item.ProjectID, &item.Subject, &item.Role, &item.Status,
		&item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return ProjectMembership{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProjectMembership{}, err
	}
	return item, nil
}

func (r *ProjectAccessRepository) RevokeProjectMember(
	ctx context.Context,
	projectID, actorSubject, targetSubject, requesterRole, requestID string,
) error {
	targetSubject = strings.TrimSpace(targetSubject)
	if r == nil || r.db == nil {
		return errors.New("project access repository is not configured")
	}
	if !projectAccessUUIDPattern.MatchString(projectID) ||
		!validMembershipSubject(actorSubject) || !validMembershipSubject(targetSubject) ||
		actorSubject == targetSubject || !validAuditRequestID(requestID) {
		return ErrProjectMembershipInvalid
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	actorRole := requesterRole
	if actorRole != "SYSTEM_ADMIN" {
		actorRole, err = lockActiveMemberRole(ctx, tx, projectID, actorSubject)
		if err != nil {
			return err
		}
	}
	if actorRole != "SYSTEM_ADMIN" && actorRole != "OWNER" && actorRole != "ADMIN" {
		return ErrProjectMembershipForbidden
	}
	var targetRole string
	err = tx.QueryRow(ctx, `
		SELECT role FROM project_memberships
		WHERE project_id = $1 AND subject = $2 AND status = 'ACTIVE'
		FOR UPDATE
	`, projectID, targetSubject).Scan(&targetRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrProjectMembershipNotFound
	}
	if err != nil {
		return err
	}
	if (targetRole == "OWNER" || targetRole == "ADMIN") && actorRole != "OWNER" && actorRole != "SYSTEM_ADMIN" {
		return ErrProjectMembershipForbidden
	}
	if _, err := tx.Exec(ctx, `
		SELECT set_config('traceroot.actor_subject', $1, true),
		       set_config('traceroot.request_id', NULLIF($2, ''), true)
	`, actorSubject, requestID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE project_memberships
		SET status = 'REVOKED', updated_at = now()
		WHERE project_id = $1 AND subject = $2 AND status = 'ACTIVE'
	`, projectID, targetSubject)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrProjectMembershipNotFound
	}
	return tx.Commit(ctx)
}

func lockActiveMemberRole(ctx context.Context, tx pgx.Tx, projectID, subject string) (string, error) {
	var role string
	err := tx.QueryRow(ctx, `
		SELECT role FROM project_memberships
		WHERE project_id = $1 AND subject = $2 AND status = 'ACTIVE'
		FOR UPDATE
	`, projectID, subject).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrProjectMembershipForbidden
	}
	return role, err
}

func validMembershipSubject(subject string) bool {
	return subject != "" && len(subject) <= 256 && !strings.ContainsAny(subject, "\r\n\x00")
}

func validAuditRequestID(requestID string) bool {
	if len(requestID) > 128 {
		return false
	}
	for i := 0; i < len(requestID); i++ {
		ch := requestID[i]
		if (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '.' || ch == '_' || ch == ':' || ch == '-' {
			continue
		}
		return false
	}
	return true
}

func validMembershipRole(role string) bool {
	switch role {
	case "OWNER", "ADMIN", "INVESTIGATOR", "VIEWER", "INGESTOR":
		return true
	default:
		return false
	}
}
