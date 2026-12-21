package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	domainevidence "github.com/yongdilou/TraceRoot-AI/backend/internal/domain/evidence"
)

var (
	ErrInvalidDerivedEvidence = errors.New("invalid derived evidence input")
	ErrDerivedParentMissing   = errors.New("one or more parent evidence records are unavailable in this project")

	derivedProjectIDPattern = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
	derivedEvidenceTypePattern = regexp.MustCompile("^DERIVED_[A-Z0-9_]{1,56}$")
	derivedTransformKindPattern = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,63}$")
	derivedTransformVersionPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$")
	derivedUUIDPattern = regexp.MustCompile("^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$")
)

const (
	maxDerivedEvidenceParents = 100
	maxDerivedPayloadBytes    = 2 << 20
	maxDerivedLocatorBytes    = 16 << 10
)

type DerivedEvidenceInput struct {
	ProjectID             string
	EvidenceType          string
	SourceLocator         map[string]any
	SourceVersion         string
	Payload               any
	ParentEvidenceIDs     []string
	Transformation        domainevidence.Transformation
	AdditionalTaintLabels []string
}

// CreateDerivedEvidence persists a derived payload, its provenance, and all
// direct parent links atomically. Database triggers independently enforce
// append-only lineage and monotonic taint inheritance for every writer.
func (r *EvidenceRepository) CreateDerivedEvidence(
	ctx context.Context,
	input DerivedEvidenceInput,
) (string, error) {
	if r == nil || r.db == nil {
		return "", errors.New("evidence repository is not configured")
	}
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.EvidenceType = strings.ToUpper(strings.TrimSpace(input.EvidenceType))
	input.SourceVersion = strings.TrimSpace(input.SourceVersion)
	if !derivedProjectIDPattern.MatchString(input.ProjectID) ||
		!derivedEvidenceTypePattern.MatchString(input.EvidenceType) ||
		len(input.SourceVersion) > 256 ||
		len(input.ParentEvidenceIDs) == 0 ||
		len(input.ParentEvidenceIDs) > maxDerivedEvidenceParents {
		return "", ErrInvalidDerivedEvidence
	}
	if input.SourceLocator == nil {
		input.SourceLocator = map[string]any{}
	}
	locatorJSON, err := json.Marshal(input.SourceLocator)
	if err != nil || len(locatorJSON) == 0 || len(locatorJSON) > maxDerivedLocatorBytes {
		return "", fmt.Errorf("%w: invalid or oversized source locator", ErrInvalidDerivedEvidence)
	}
	payloadJSON, err := json.Marshal(input.Payload)
	if err != nil || len(payloadJSON) == 0 || len(payloadJSON) > maxDerivedPayloadBytes {
		return "", fmt.Errorf("%w: invalid or oversized payload", ErrInvalidDerivedEvidence)
	}

	parentIDs := make([]string, 0, len(input.ParentEvidenceIDs))
	seen := make(map[string]struct{}, len(input.ParentEvidenceIDs))
	for _, id := range input.ParentEvidenceIDs {
		id = strings.TrimSpace(id)
		if !derivedUUIDPattern.MatchString(id) {
			return "", ErrInvalidDerivedEvidence
		}
		if _, exists := seen[id]; exists {
			return "", ErrInvalidDerivedEvidence
		}
		seen[id] = struct{}{}
		parentIDs = append(parentIDs, strings.ToLower(id))
	}
	sort.Strings(parentIDs)

	input.Transformation.Kind = strings.ToUpper(strings.TrimSpace(input.Transformation.Kind))
	input.Transformation.Version = strings.TrimSpace(input.Transformation.Version)
	input.Transformation.Description = strings.TrimSpace(input.Transformation.Description)
	if !derivedTransformKindPattern.MatchString(input.Transformation.Kind) ||
		!derivedTransformVersionPattern.MatchString(input.Transformation.Version) ||
		len(input.Transformation.Description) > 2000 {
		return "", ErrInvalidDerivedEvidence
	}
	if input.Transformation.OccurredAt.IsZero() {
		input.Transformation.OccurredAt = time.Now().UTC()
	} else {
		input.Transformation.OccurredAt = input.Transformation.OccurredAt.UTC()
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	// Lock and read every parent in one stable order. The DB trigger rechecks
	// labels at link insertion and propagates any concurrent later additions.
	args := []any{input.ProjectID}
	placeholders := make([]string, len(parentIDs))
	for i, id := range parentIDs {
		args = append(args, id)
		placeholders[i] = fmt.Sprintf("$%d::uuid", i+2)
	}
	query := "SELECT id::text, taint_labels FROM evidence WHERE project_id = $1 AND id IN (" +
		strings.Join(placeholders, ",") + ") ORDER BY id FOR SHARE"
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return "", err
	}
	parents := make([]domainevidence.ParentEvidence, 0, len(parentIDs))
	for rows.Next() {
		var parent domainevidence.ParentEvidence
		var labelsJSON []byte
		if err := rows.Scan(&parent.ID, &labelsJSON); err != nil {
			rows.Close()
			return "", err
		}
		if err := json.Unmarshal(labelsJSON, &parent.TaintLabels); err != nil {
			rows.Close()
			return "", fmt.Errorf("decode parent evidence taint labels: %w", err)
		}
		if parent.TaintLabels == nil {
			parent.TaintLabels = []string{}
		}
		parents = append(parents, parent)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	rows.Close()
	if len(parents) != len(parentIDs) {
		return "", ErrDerivedParentMissing
	}

	sum := sha256.Sum256(payloadJSON)
	payloadHash := hex.EncodeToString(sum[:])
	provenance, err := domainevidence.BuildDerivedProvenance(
		string(locatorJSON), parents, input.Transformation, input.AdditionalTaintLabels...,
	)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDerivedEvidence, err)
	}
	provenance.SourceVersion = input.SourceVersion
	provenanceJSON, err := json.Marshal(provenance)
	if err != nil {
		return "", err
	}
	taintJSON, err := json.Marshal(provenance.TaintLabels)
	if err != nil {
		return "", err
	}

	var evidenceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO evidence (
			project_id, evidence_type, source_locator, source_version,
			content_hash, provenance, taint_labels, lifecycle_status, captured_at
		) VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, 'ACTIVE', $8)
		RETURNING id::text
	`, input.ProjectID, input.EvidenceType, locatorJSON, input.SourceVersion,
		payloadHash, provenanceJSON, taintJSON, input.Transformation.OccurredAt).Scan(&evidenceID)
	if err != nil {
		return "", err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO evidence_payloads (evidence_id, payload, payload_sha256)
		VALUES ($1, $2, $3)
	`, evidenceID, payloadJSON, payloadHash)
	if err != nil {
		return "", err
	}

	for _, parentID := range parentIDs {
		_, err = tx.Exec(ctx, `
			INSERT INTO evidence_derivations (
				project_id, derived_evidence_id, parent_evidence_id,
				transformation_kind, transformation_version, description
			) VALUES ($1, $2, $3, $4, $5, $6)
		`, input.ProjectID, evidenceID, parentID, input.Transformation.Kind,
			input.Transformation.Version, input.Transformation.Description)
		if err != nil {
			return "", err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return evidenceID, nil
}
