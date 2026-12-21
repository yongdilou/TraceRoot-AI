package codeimpact

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

var (
	ErrUnavailable  = errors.New("code impact analysis is unavailable")
	ErrInvalidInput = errors.New("invalid code impact input")
	ErrNotFound     = errors.New("deployment baseline or registered repository was not found")
)

var (
	uuidPattern        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	environmentPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	commitPattern      = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)
)

type Input struct {
	ProjectID          string
	RepositoryID       string
	Environment        string
	CandidateCommitSHA string
	Limit              int
}

type FileChange struct {
	Path                  string   `json:"path"`
	ChangeType            string   `json:"change_type"`
	BaseIndexStatus       string   `json:"base_index_status"`
	BaseParseStatus       string   `json:"base_parse_status"`
	CandidateIndexStatus  string   `json:"candidate_index_status"`
	CandidateParseStatus  string   `json:"candidate_parse_status"`
	BaseContentSHA256     string   `json:"base_content_sha256,omitempty"`
	CandidateContentSHA256 string  `json:"candidate_content_sha256,omitempty"`
	SymbolsBefore         []string `json:"symbols_before"`
	SymbolsAfter          []string `json:"symbols_after"`
}

type Impact struct {
	SubjectKind               string   `json:"subject_kind"`
	SubjectID                 string   `json:"subject_id"`
	SubjectLabel              string   `json:"subject_label"`
	SubjectStatus             string   `json:"subject_status"`
	RelationType              string   `json:"relation_type"`
	EvidenceID                string   `json:"evidence_id"`
	EvidenceCommitSHA         string   `json:"evidence_commit_sha,omitempty"`
	EvidenceContentHash       string   `json:"evidence_content_hash"`
	EvidenceLifecycleStatus   string   `json:"evidence_lifecycle_status"`
	EvidenceExpiresAt         string   `json:"evidence_expires_at,omitempty"`
	EvidenceTaintLabels       []string `json:"evidence_taint_labels"`
	SourcePath                string   `json:"source_path"`
	MatchBasis                string   `json:"match_basis"`
	ImpactStatus              string   `json:"impact_status"`
}

type CallGraphNode struct {
	SymbolKey     string `json:"symbol_key"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	QualifiedName string `json:"qualified_name"`
	Path          string `json:"path"`
	Depth         int    `json:"depth"`
	Role          string `json:"role"`
}

type CallGraphEdge struct {
	SourceSymbolKey     string `json:"source_symbol_key"`
	TargetSymbolKey     string `json:"target_symbol_key"`
	SourceQualifiedName string `json:"source_qualified_name"`
	TargetQualifiedName string `json:"target_qualified_name"`
	SourcePath          string `json:"source_path"`
	TargetPath          string `json:"target_path"`
	RelationType        string `json:"relation_type"`
	LineNumber          int    `json:"line_number"`
	Depth               int    `json:"depth"`
}

type CallGraph struct {
	SnapshotSide              string          `json:"snapshot_side"`
	CommitSHA                 string          `json:"commit_sha"`
	SnapshotStatus            string          `json:"snapshot_status"`
	AnalysisStatus            string          `json:"analysis_status"`
	SeedCount                 int             `json:"seed_count"`
	NodeCount                 int             `json:"node_count"`
	EdgeCount                 int             `json:"edge_count"`
	UnresolvedCallEdgeCount   int             `json:"unresolved_call_edge_count"`
	PartialChangedFileCount   int             `json:"partial_changed_file_count"`
	DepthLimit                int             `json:"depth_limit"`
	DepthLimited              bool            `json:"depth_limited"`
	Truncated                 bool            `json:"truncated"`
	Nodes                     []CallGraphNode `json:"nodes"`
	Edges                     []CallGraphEdge `json:"edges"`
}

type Report struct {
	ProjectID       string          `json:"project_id"`
	RepositoryID    string          `json:"repository_id"`
	RepositoryName  string          `json:"repository_name"`
	Environment     string          `json:"environment"`
	BaselineCommitSHA string        `json:"baseline_commit_sha"`
	BaselineTrustStatus string      `json:"baseline_trust_status"`
	CandidateCommitSHA string       `json:"candidate_commit_sha"`
	AncestryStatus  string          `json:"ancestry_status"`
	AnalysisStatus  string          `json:"analysis_status"`
	Files           []FileChange    `json:"files"`
	Impacts         []Impact        `json:"impacts"`
	CallGraphs      []CallGraph     `json:"call_graphs"`
	ChangedFileCount int            `json:"changed_file_count"`
	ImpactCount     int             `json:"impact_count"`
	GraphNodeCount  int             `json:"graph_node_count"`
	GraphEdgeCount  int             `json:"graph_edge_count"`
	GraphTruncated  bool            `json:"graph_truncated"`
	Truncated       bool            `json:"truncated"`
	GeneratedAt     time.Time       `json:"generated_at"`
	Semantics       []string        `json:"semantics"`
}

type BaselineStore interface {
	Latest(context.Context, string, string, string) (deploymentbaseline.Record, error)
}

type GitReader interface {
	CheckAncestry(context.Context, string, string, string) (string, error)
	DiffPaths(context.Context, string, string, string, int) ([]gitreadonly.ChangedPath, bool, error)
}

type ImpactStore interface {
	AnalyzeChangedPaths(context.Context, string, string, string, string, []gitreadonly.ChangedPath) ([]FileChange, []Impact, bool, error)
	AnalyzeCallGraph(context.Context, string, string, string, string, []gitreadonly.ChangedPath, int, int, int) ([]CallGraph, bool, error)
}

type Service struct {
	baselines BaselineStore
	git       GitReader
	store     ImpactStore
}

func NewService(baselines BaselineStore, git GitReader, store ImpactStore) *Service {
	return &Service{baselines: baselines, git: git, store: store}
}

func (s *Service) Enabled() bool {
	return s != nil && s.baselines != nil && s.git != nil && s.store != nil
}

func (s *Service) Analyze(ctx context.Context, in Input) (Report, error) {
	if !s.Enabled() {
		return Report{}, ErrUnavailable
	}
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.RepositoryID = strings.TrimSpace(in.RepositoryID)
	in.Environment = strings.ToLower(strings.TrimSpace(in.Environment))
	in.CandidateCommitSHA = strings.ToLower(strings.TrimSpace(in.CandidateCommitSHA))
	if !uuidPattern.MatchString(in.ProjectID) || !uuidPattern.MatchString(in.RepositoryID) ||
		!environmentPattern.MatchString(in.Environment) || !commitPattern.MatchString(in.CandidateCommitSHA) {
		return Report{}, ErrInvalidInput
	}
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 200 {
		return Report{}, ErrInvalidInput
	}

	baseline, err := s.baselines.Latest(ctx, in.ProjectID, in.RepositoryID, in.Environment)
	if err != nil {
		if errors.Is(err, deploymentbaseline.ErrNotFound) {
			return Report{}, ErrNotFound
		}
		return Report{}, err
	}

	report := Report{
		ProjectID: in.ProjectID, RepositoryID: in.RepositoryID, RepositoryName: baseline.RepositoryName,
		Environment: in.Environment, BaselineCommitSHA: baseline.CommitSHA, BaselineTrustStatus: baseline.TrustStatus,
		CandidateCommitSHA: in.CandidateCommitSHA, GeneratedAt: time.Now().UTC(),
		Files: []FileChange{}, Impacts: []Impact{}, CallGraphs: []CallGraph{},
		Semantics: []string{
			"The baseline is the latest declaration for this repository/environment. ANONYMOUS_DECLARATION and UNVERIFIED_TELEMETRY are not authenticated deployment attestations.",
			"Git ancestry confirms commit graph relationship only. It does not prove a release was approved, deployed, or is running in a particular environment.",
			"Path diff is produced only when the candidate is the same commit or a verified descendant of the declared baseline. Diverged, unrelated, shallow or unavailable history is not diffed.",
			"Direct knowledge links require a GIT_BLOB evidence record for the same repository/path and an exact baseline commit or indexed baseline content-hash match. They remain POTENTIALLY_AFFECTED, not proven false.",
			"Transitive propagation traverses only resolved CALLS and EXECUTES_SQL edges from the exact baseline and candidate snapshots, in the reverse caller direction. Baseline and candidate graphs are evaluated separately.",
			"Call-graph reachability is structural metadata, not runtime execution, business causality, or evidence that a linked Claim/Hypothesis is affected. It does not create indirect knowledge links.",
			"Unresolved edges, partial snapshots, unindexed changed files, depth limits and node/edge caps are disclosed. Imports, route registration, dynamic dispatch, reflection and runtime-only relationships are not traversed.",
			"No Claim, Hypothesis, test result, Negative Knowledge, evidence lifecycle or deployment declaration is modified.",
		},
	}

	ancestry, err := s.git.CheckAncestry(ctx, in.RepositoryID, baseline.CommitSHA, in.CandidateCommitSHA)
	if err != nil {
		return Report{}, err
	}
	report.AncestryStatus = ancestry
	switch ancestry {
	case gitreadonly.AncestrySame:
		report.AnalysisStatus = "NO_VERSION_CHANGE"
		return report, nil
	case gitreadonly.AncestryAncestor:
	case gitreadonly.AncestryNotAncestor:
		report.AnalysisStatus = "CANDIDATE_NOT_DESCENDANT"
		return report, nil
	default:
		report.AnalysisStatus = "ANCESTRY_UNKNOWN"
		return report, nil
	}

	paths, pathTruncated, err := s.git.DiffPaths(ctx, in.RepositoryID, baseline.CommitSHA, in.CandidateCommitSHA, in.Limit)
	if err != nil {
		if errors.Is(err, gitreadonly.ErrDiffNotDescendant) {
			report.AnalysisStatus = "CANDIDATE_NOT_DESCENDANT"
			return report, nil
		}
		if errors.Is(err, gitreadonly.ErrDiffHistoryUnknown) {
			report.AnalysisStatus = "ANCESTRY_UNKNOWN"
			return report, nil
		}
		return Report{}, err
	}

	files, impacts, impactTruncated, err := s.store.AnalyzeChangedPaths(
		ctx, in.ProjectID, in.RepositoryID, baseline.CommitSHA, in.CandidateCommitSHA, paths,
	)
	if err != nil {
		return Report{}, err
	}
	graphs, graphTruncated, err := s.store.AnalyzeCallGraph(
		ctx, in.ProjectID, in.RepositoryID, baseline.CommitSHA, in.CandidateCommitSHA,
		paths, 4, 300, 600,
	)
	if err != nil {
		return Report{}, err
	}

	report.Files = files
	report.Impacts = impacts
	report.CallGraphs = graphs
	report.ChangedFileCount = len(paths)
	report.ImpactCount = len(impacts)
	report.GraphTruncated = graphTruncated
	for _, graph := range graphs {
		report.GraphNodeCount += graph.NodeCount
		report.GraphEdgeCount += graph.EdgeCount
	}
	report.Truncated = pathTruncated || impactTruncated || graphTruncated
	report.AnalysisStatus = "ANALYZED"
	if report.Truncated {
		report.AnalysisStatus = "ANALYZED_TRUNCATED"
	}
	return report, nil
}
