package reconciliation

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("reconciliation repository is unavailable")
	ErrInvalidInput = errors.New("invalid reconciliation input")
)

var projectIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Item is a read-only explanation of why a persisted assertion may need revalidation.
// It never changes the assertion, evidence lifecycle, or any review decision.
type Item struct {
	SubjectKind string `json:"subject_kind"`
	SubjectID string `json:"subject_id"`
	SubjectLabel string `json:"subject_label"`
	SubjectStatus string `json:"subject_status"`
	RelationType string `json:"relation_type"`
	EvidenceID string `json:"evidence_id"`
	EvidenceType string `json:"evidence_type"`
	EvidenceLifecycleStatus string `json:"evidence_lifecycle_status"`
	EvidenceFreshness string `json:"evidence_freshness"`
	EvidenceExpiresAt string `json:"evidence_expires_at,omitempty"`
	EvidenceSourceVersion string `json:"evidence_source_version,omitempty"`
	SourceAssessment string `json:"source_assessment"`
	SourcePath string `json:"source_path,omitempty"`
	OriginalCommitSHA string `json:"original_commit_sha,omitempty"`
	ComparedCommitSHA string `json:"compared_commit_sha,omitempty"`
	CapturedContentHash string `json:"captured_content_hash,omitempty"`
	ComparedContentHash string `json:"compared_content_hash,omitempty"`
	ReasonCode string `json:"reason_code"`
	RecommendedAction string `json:"recommended_action"`
}

type Report struct {
	ProjectID string `json:"project_id"`
	GeneratedAt time.Time `json:"generated_at"`
	Items []Item `json:"items"`
	ReturnedCount int `json:"returned_count"`
	Truncated bool `json:"truncated"`
	Semantics []string `json:"semantics"`
}

type Repository interface {
	ListRevalidationCandidates(context.Context, string, int) ([]Item, bool, error)
}

type Service struct { repository Repository }

func NewService(repository Repository) *Service { return &Service{repository: repository} }
func (s *Service) Enabled() bool { return s != nil && s.repository != nil }

func (s *Service) Preview(ctx context.Context, projectID string, limit int) (Report, error) {
	if !s.Enabled() { return Report{}, ErrUnavailable }
	projectID = strings.TrimSpace(projectID)
	if !projectIDPattern.MatchString(projectID) || limit < 1 || limit > 200 {
		return Report{}, ErrInvalidInput
	}
	items, truncated, err := s.repository.ListRevalidationCandidates(ctx, projectID, limit)
	if err != nil { return Report{}, err }
	if items == nil { items = []Item{} }
	return Report{
		ProjectID: projectID,
		GeneratedAt: time.Now().UTC(),
		Items: items,
		ReturnedCount: len(items),
		Truncated: truncated,
		Semantics: []string{
			"This is a read-only revalidation preview. It does not update evidence, Claims, Hypotheses, test results, or negative-knowledge records.",
			"GIT_BLOB evidence is compared only with a newer indexed snapshot of the same registered repository and exact source path. A content difference is a review trigger, not proof that the code change caused an incident.",
			"A missing later-indexed snapshot or missing original indexed snapshot is UNKNOWN, not evidence that the source is unchanged.",
			"Snapshot ordering uses indexed-record creation time only; it does not establish Git ancestry or branch membership. A snapshot from another branch can therefore be a review candidate and must be checked manually.",
			"A newer indexed snapshot is not a deployment record and does not prove which commit is running in any environment.",
			"Non-Git evidence is included only when its persisted lifecycle is non-ACTIVE or its expires_at has passed. Log and trace metadata do not independently attest the running binary.",
			"Only explicit persisted Claim, Hypothesis, Hypothesis Test, and Negative Knowledge evidence links are traversed. Unlinked evidence and semantic dependencies are not inferred.",
			"An operator must inspect the source diff, re-run relevant checks, and record a new assessment explicitly. No finding is automatically promoted, invalidated, or resolved.",
		},
	}, nil
}
