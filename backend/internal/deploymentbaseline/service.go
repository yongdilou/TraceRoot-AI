package deploymentbaseline

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrUnavailable = errors.New("deployment baseline repository is unavailable")
	ErrInvalidInput = errors.New("invalid deployment baseline input")
	ErrNotFound = errors.New("deployment baseline was not found")
	ErrEvidenceMismatch = errors.New("runtime evidence does not match the declared deployment tuple")
)

var (
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	commitPattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)
	environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	deploymentIDPattern = regexp.MustCompile(`^[[:print:]]+$`)
)

type SourceKind string

const (
	SourceManualDeclaration SourceKind = "MANUAL_DECLARATION"
	SourceOTelReported SourceKind = "OTEL_REPORTED"
)

type Record struct {
	ID string `json:"id"`
	ProjectID string `json:"project_id"`
	RepositoryID string `json:"repository_id"`
	RepositoryName string `json:"repository_name"`
	Environment string `json:"environment"`
	DeploymentID string `json:"deployment_id"`
	CommitSHA string `json:"commit_sha"`
	SourceKind SourceKind `json:"source_kind"`
	TrustStatus string `json:"trust_status"`
	EvidenceID string `json:"evidence_id,omitempty"`
	AttestationNote string `json:"attestation_note"`
	ActorType string `json:"actor_type"`
	ActorID string `json:"actor_id"`
	CreatedAt time.Time `json:"created_at"`
	RecordHash string `json:"record_hash"`
}

type CreateInput struct {
	ProjectID string
	RepositoryID string
	Environment string
	DeploymentID string
	CommitSHA string
	SourceKind SourceKind
	EvidenceID string
	AttestationNote string
}

type ListFilter struct {
	ProjectID string
	RepositoryID string
	Environment string
	Limit int
	Offset int
}

type CompareInput struct {
	ProjectID string
	RepositoryID string
	Environment string
	CommitSHA string
}

type Comparison struct {
	ProjectID string `json:"project_id"`
	RepositoryID string `json:"repository_id"`
	Environment string `json:"environment"`
	CandidateCommitSHA string `json:"candidate_commit_sha"`
	Baseline Record `json:"baseline"`
	BaselineToCandidate string `json:"baseline_to_candidate"`
	CandidateToBaseline string `json:"candidate_to_baseline"`
	VersionRelation string `json:"version_relation"`
	Interpretation string `json:"interpretation"`
	GeneratedAt time.Time `json:"generated_at"`
}

type Store interface {
	Create(context.Context, CreateInput) (Record, error)
	List(context.Context, ListFilter) ([]Record, error)
	Latest(context.Context, string, string, string) (Record, error)
}

type AncestryVerifier interface {
	CheckAncestry(context.Context, string, string, string) (string, error)
}

type Service struct {
	store Store
	ancestry AncestryVerifier
}

func NewService(store Store, ancestry AncestryVerifier) *Service {
	return &Service{store: store, ancestry: ancestry}
}

func (s *Service) Enabled() bool { return s != nil && s.store != nil }
func (s *Service) AncestryEnabled() bool { return s != nil && s.ancestry != nil }

func (s *Service) Create(ctx context.Context, input CreateInput) (Record, error) {
	if !s.Enabled() { return Record{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.RepositoryID = strings.TrimSpace(input.RepositoryID)
	input.Environment = strings.ToLower(strings.TrimSpace(input.Environment))
	input.DeploymentID = strings.TrimSpace(input.DeploymentID)
	input.CommitSHA = strings.ToLower(strings.TrimSpace(input.CommitSHA))
	input.SourceKind = SourceKind(strings.ToUpper(strings.TrimSpace(string(input.SourceKind))))
	input.EvidenceID = strings.TrimSpace(input.EvidenceID)
	input.AttestationNote = strings.TrimSpace(input.AttestationNote)
	if !uuidPattern.MatchString(input.ProjectID) || !uuidPattern.MatchString(input.RepositoryID) ||
		!environmentPattern.MatchString(input.Environment) ||
		len(input.DeploymentID) < 1 || len(input.DeploymentID) > 200 || !deploymentIDPattern.MatchString(input.DeploymentID) ||
		!commitPattern.MatchString(input.CommitSHA) || len(input.AttestationNote) < 10 || len(input.AttestationNote) > 2000 {
		return Record{}, ErrInvalidInput
	}
	switch input.SourceKind {
	case SourceManualDeclaration:
		if input.EvidenceID != "" { return Record{}, fmt.Errorf("%w: MANUAL_DECLARATION must not reference telemetry evidence", ErrInvalidInput) }
	case SourceOTelReported:
		if !uuidPattern.MatchString(input.EvidenceID) { return Record{}, fmt.Errorf("%w: OTEL_REPORTED requires an evidence UUID", ErrInvalidInput) }
	default:
		return Record{}, ErrInvalidInput
	}
	return s.store.Create(ctx, input)
}

func (s *Service) List(ctx context.Context, filter ListFilter) ([]Record, error) {
	if !s.Enabled() { return nil, ErrUnavailable }
	filter.ProjectID = strings.TrimSpace(filter.ProjectID)
	filter.RepositoryID = strings.TrimSpace(filter.RepositoryID)
	filter.Environment = strings.ToLower(strings.TrimSpace(filter.Environment))
	if !uuidPattern.MatchString(filter.ProjectID) || filter.Limit < 1 || filter.Limit > 100 || filter.Offset < 0 || filter.Offset > 100000 {
		return nil, ErrInvalidInput
	}
	if filter.RepositoryID != "" && !uuidPattern.MatchString(filter.RepositoryID) { return nil, ErrInvalidInput }
	if filter.Environment != "" && !environmentPattern.MatchString(filter.Environment) { return nil, ErrInvalidInput }
	return s.store.List(ctx, filter)
}

func (s *Service) Compare(ctx context.Context, input CompareInput) (Comparison, error) {
	if !s.Enabled() { return Comparison{}, ErrUnavailable }
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.RepositoryID = strings.TrimSpace(input.RepositoryID)
	input.Environment = strings.ToLower(strings.TrimSpace(input.Environment))
	input.CommitSHA = strings.ToLower(strings.TrimSpace(input.CommitSHA))
	if !uuidPattern.MatchString(input.ProjectID) || !uuidPattern.MatchString(input.RepositoryID) ||
		!environmentPattern.MatchString(input.Environment) || !commitPattern.MatchString(input.CommitSHA) {
		return Comparison{}, ErrInvalidInput
	}
	baseline, err := s.store.Latest(ctx, input.ProjectID, input.RepositoryID, input.Environment)
	if err != nil { return Comparison{}, err }

	comparison := Comparison{
		ProjectID: input.ProjectID, RepositoryID: input.RepositoryID, Environment: input.Environment,
		CandidateCommitSHA: input.CommitSHA, Baseline: baseline, GeneratedAt: time.Now().UTC(),
		BaselineToCandidate: "UNKNOWN", CandidateToBaseline: "UNKNOWN",
		VersionRelation: "ANCESTRY_UNAVAILABLE",
		Interpretation: "The declared baseline is not identity-verified. Git ancestry describes repository history only; it does not prove that the declared commit was deployed or is currently running.",
	}
	if !s.AncestryEnabled() {
		comparison.Interpretation += " A read-only local Git mirror is not configured, so commit ancestry could not be checked."
		return comparison, nil
	}
	baseToCandidate, err := s.ancestry.CheckAncestry(ctx, input.RepositoryID, baseline.CommitSHA, input.CommitSHA)
	if err != nil { return Comparison{}, err }
	candidateToBase, err := s.ancestry.CheckAncestry(ctx, input.RepositoryID, input.CommitSHA, baseline.CommitSHA)
	if err != nil { return Comparison{}, err }
	comparison.BaselineToCandidate = baseToCandidate
	comparison.CandidateToBaseline = candidateToBase
	switch {
	case baseToCandidate == "SAME_COMMIT" && candidateToBase == "SAME_COMMIT":
		comparison.VersionRelation = "EXACT_MATCH"
	case baseToCandidate == "ANCESTOR" && candidateToBase == "NOT_ANCESTOR":
		comparison.VersionRelation = "CANDIDATE_DESCENDS_FROM_BASELINE"
	case baseToCandidate == "NOT_ANCESTOR" && candidateToBase == "ANCESTOR":
		comparison.VersionRelation = "CANDIDATE_ANCESTOR_OF_BASELINE"
	case baseToCandidate == "NOT_ANCESTOR" && candidateToBase == "NOT_ANCESTOR":
		comparison.VersionRelation = "DIVERGED_OR_UNRELATED"
		comparison.Interpretation += " Neither commit is an ancestor of the other in the available mirror history."
	default:
		comparison.VersionRelation = "UNKNOWN"
		comparison.Interpretation += " One or both commit relationships could not be established, for example because commit objects are missing or history is shallow."
	}
	return comparison, nil
}
