package investigationrunner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codegraph"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigation"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/investigationevent"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/logsearch"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/runtimetrace"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/sourcecode"
)

const (
	maxSynchronousRunDuration = 25 * time.Second
	maxLogResults             = 50
	maxTraceResults           = 100
	maxSourceFiles             = 3
)

var (
	ErrUnavailable  = errors.New("investigation runner is not configured")
	ErrInvalidInput = errors.New("invalid investigation run request")
)

type InvestigationReader interface {
	GetByID(ctx context.Context, id string) (investigation.Investigation, error)
}

type EventAppender interface {
	Append(ctx context.Context, investigationID string, kind investigationevent.EventType,
		actor investigationevent.ActorType, actorID, requestID, correlationID string,
		payload []byte) (investigationevent.Event, error)
}

type LogSearcher interface {
	Search(ctx context.Context, input logsearch.SearchInput) (logsearch.SearchResponse, error)
}

type RuntimeTraceReader interface {
	List(ctx context.Context, filter runtimetrace.SpanFilter) (runtimetrace.SpanPage, error)
}

type CodeGraphReader interface {
	TraceCallChain(ctx context.Context, repositoryID, commitSHA, symbolKey string,
		maxDepth, maxNodes int) (codegraph.CallChain, error)
}

type SourceReader interface {
	ReadFile(ctx context.Context, repositoryID, commitSHA, filePath string) (sourcecode.File, error)
}

type RepositoryReader interface {
	GetByID(ctx context.Context, id string) (repository.Repository, error)
}

type Step struct {
	ID              string          `json:"id,omitempty"`
	InvestigationID string          `json:"investigation_id"`
	RunID           string          `json:"run_id"`
	StepNo          int             `json:"step_no"`
	ToolName        string          `json:"tool_name"`
	Purpose         string          `json:"purpose"`
	InputSummary    json.RawMessage `json:"input_summary"`
	OutputSummary   json.RawMessage `json:"output_summary"`
	Status          string          `json:"status"`
	DurationMS      int64           `json:"duration_ms"`
	TokenUsage      json.RawMessage `json:"token_usage"`
	CreatedAt       time.Time       `json:"created_at,omitempty"`
}

type StepStore interface {
	AppendStep(ctx context.Context, investigationID string, step Step) (Step, error)
	ListSteps(ctx context.Context, investigationID, runID string, limit int) ([]Step, error)
}

type BudgetUsage struct {
	MaxQueries           int `json:"max_queries"`
	QueriesUsed          int `json:"queries_used"`
	MaxTokens            int `json:"max_tokens"`
	TokensUsed           int `json:"tokens_used"`
	RequestedDurationSec int `json:"requested_duration_seconds"`
	EffectiveDurationSec int `json:"effective_duration_seconds"`
}

type RunResult struct {
	InvestigationID  string      `json:"investigation_id"`
	RunID            string      `json:"run_id"`
	Status           string      `json:"status"`
	CausalConclusion string      `json:"causal_conclusion"`
	Summary          string      `json:"summary"`
	StartedAt        time.Time   `json:"started_at"`
	CompletedAt      time.Time   `json:"completed_at"`
	Budget           BudgetUsage `json:"budget"`
	EvidenceIDs      []string    `json:"evidence_ids"`
	Warnings         []string    `json:"warnings"`
	Steps            []Step      `json:"steps"`
}

type Service struct {
	investigations InvestigationReader
	events         EventAppender
	steps          StepStore
	logs           LogSearcher
	traces         RuntimeTraceReader
	code           CodeGraphReader
	source         SourceReader
	repositories   RepositoryReader
}

func NewService(
	investigations InvestigationReader,
	events EventAppender,
	steps StepStore,
	logs LogSearcher,
	traces RuntimeTraceReader,
	code CodeGraphReader,
	source SourceReader,
	repositories RepositoryReader,
) *Service {
	return &Service{
		investigations: investigations,
		events: events,
		steps: steps,
		logs: logs,
		traces: traces,
		code: code,
		source: source,
		repositories: repositories,
	}
}

func (s *Service) Enabled() bool {
	return s != nil && s.investigations != nil && s.events != nil && s.steps != nil
}

// Run executes a deterministic, bounded collection plan using only persisted,
// explicitly supplied anchors. It does not infer a root cause or execute user code.
func (s *Service) Run(ctx context.Context, investigationID, requestID string) (RunResult, error) {
	if !s.Enabled() {
		return RunResult{}, ErrUnavailable
	}
	investigationID = strings.TrimSpace(investigationID)
	if !isUUID(investigationID) {
		return RunResult{}, ErrInvalidInput
	}

	item, err := s.investigations.GetByID(ctx, investigationID)
	if err != nil {
		return RunResult{}, err
	}

	var anchors investigation.Anchors
	if err := json.Unmarshal(item.InputAnchors, &anchors); err != nil {
		return RunResult{}, fmt.Errorf("%w: stored investigation anchors are invalid", ErrInvalidInput)
	}
	if err := investigation.ValidateAnchors(anchors); err != nil {
		return RunResult{}, fmt.Errorf("%w: persisted anchors failed validation", ErrInvalidInput)
	}
	var budget investigation.Budget
	if err := json.Unmarshal(item.Budget, &budget); err != nil {
		return RunResult{}, fmt.Errorf("%w: stored investigation budget is invalid", ErrInvalidInput)
	}
	budget = normalizeBudget(budget)
	if budget.MaxQueries < 1 || budget.MaxQueries > 100 ||
		budget.MaxTokens < 1000 || budget.MaxTokens > 200000 ||
		budget.MaxDurationSeconds < 30 || budget.MaxDurationSeconds > 1800 {
		return RunResult{}, fmt.Errorf("%w: stored investigation budget is outside permitted limits", ErrInvalidInput)
	}

	startedAt := time.Now().UTC()
	runID, err := newUUID()
	if err != nil {
		return RunResult{}, fmt.Errorf("create investigation run ID: %w", err)
	}
	effectiveDuration := time.Duration(budget.MaxDurationSeconds) * time.Second
	if effectiveDuration > maxSynchronousRunDuration {
		effectiveDuration = maxSynchronousRunDuration
	}
	startPayload, _ := json.Marshal(map[string]any{
		"trigger": "MANUAL_API",
		"run_id": runID,
		"plan": []string{"RUNTIME_TRACE_LIST", "LOG_SEARCH", "CODE_CALL_CHAIN", "CODE_FILE_READ"},
		"max_queries": budget.MaxQueries,
		"effective_duration_seconds": int(effectiveDuration.Seconds()),
	})
	if _, err := s.events.Append(ctx, investigationID, investigationevent.EventInvestigationRunStarted,
		investigationevent.ActorSystem, "bounded-orchestrator", requestID, runID, startPayload); err != nil {
		return RunResult{}, fmt.Errorf("append investigation run start event: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, effectiveDuration)
	defer cancel()

	result := RunResult{
		InvestigationID: investigationID,
		RunID: runID,
		Status: "BLOCKED",
		CausalConclusion: "NOT_EVALUATED",
		StartedAt: startedAt,
		Budget: BudgetUsage{
			MaxQueries: budget.MaxQueries,
			MaxTokens: budget.MaxTokens,
			RequestedDurationSec: budget.MaxDurationSeconds,
			EffectiveDurationSec: int(effectiveDuration.Seconds()),
		},
		EvidenceIDs: []string{},
		Warnings: []string{},
		Steps: []Step{},
	}
	succeeded := 0

	record := func(toolName, purpose, status string, input, output any, began time.Time) error {
		inputJSON, marshalErr := json.Marshal(input)
		if marshalErr != nil {
			return marshalErr
		}
		outputJSON, marshalErr := json.Marshal(output)
		if marshalErr != nil {
			return marshalErr
		}
		step := Step{
			InvestigationID: investigationID,
			RunID: runID,
			ToolName: toolName,
			Purpose: purpose,
			InputSummary: inputJSON,
			OutputSummary: outputJSON,
			Status: status,
			DurationMS: time.Since(began).Milliseconds(),
			TokenUsage: json.RawMessage("{}"),
		}
		stored, storeErr := s.steps.AppendStep(ctx, investigationID, step)
		if storeErr != nil {
			return fmt.Errorf("persist investigation step %s: %w", toolName, storeErr)
		}
		result.Steps = append(result.Steps, stored)
		return nil
	}

	addEvidence := func(ids ...string) {
		seen := make(map[string]struct{}, len(result.EvidenceIDs))
		for _, id := range result.EvidenceIDs {
			seen[id] = struct{}{}
		}
		for _, id := range ids {
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			result.EvidenceIDs = append(result.EvidenceIDs, id)
		}
	}

	runBlocked := func(tool, purpose, code string, input any) error {
		return record(tool, purpose, "BLOCKED", input, map[string]any{"reason_code": code}, time.Now())
	}
	runSkipped := func(tool, purpose, code string, input any) error {
		return record(tool, purpose, "SKIPPED", input, map[string]any{"reason_code": code}, time.Now())
	}

	queriesAvailable := func() bool { return result.Budget.QueriesUsed < result.Budget.MaxQueries }
	bumpQuery := func() { result.Budget.QueriesUsed++ }

	if anchors.TraceID == "" {
		if err := runSkipped("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", "TRACE_ID_NOT_PROVIDED", map[string]any{}); err != nil {
			return RunResult{}, err
		}
	} else if s.traces == nil {
		result.Warnings = append(result.Warnings, "Runtime trace connector is not configured.")
		if err := runBlocked("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", "RUNTIME_TRACE_CONNECTOR_NOT_CONFIGURED", map[string]any{"trace_id_provided": anchors.TraceID != "", "service_filter_used": false}); err != nil {
			return RunResult{}, err
		}
	} else if runCtx.Err() != nil {
		result.Warnings = append(result.Warnings, "Run duration budget expired before runtime trace retrieval.")
		if err := runBlocked("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", "RUN_DURATION_BUDGET_EXHAUSTED", map[string]any{}); err != nil {
			return RunResult{}, err
		}
	} else if !queriesAvailable() {
		result.Warnings = append(result.Warnings, "Query budget was exhausted before runtime trace retrieval.")
		if err := runBlocked("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", "QUERY_BUDGET_EXHAUSTED", map[string]any{}); err != nil {
			return RunResult{}, err
		}
	} else {
		began := time.Now()
		bumpQuery()
		page, queryErr := s.traces.List(runCtx, runtimetrace.SpanFilter{
			ProjectID: item.ProjectID,
			TraceID: anchors.TraceID,
			ServiceName: "",
			Limit: maxTraceResults,
		})
		if queryErr != nil {
			status, code := failureStatus(runCtx, queryErr)
			result.Warnings = append(result.Warnings, "Runtime trace retrieval did not complete: "+code)
			if err := record("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", status,
				map[string]any{"trace_id_provided": anchors.TraceID != "", "service_filter_used": false},
				map[string]any{"reason_code": code}, began); err != nil {
				return RunResult{}, err
			}
		} else {
			ids := make([]string, 0, len(page.Items))
			matchedSymbols := 0
			unresolvedSnapshots := 0
			for _, span := range page.Items {
				ids = append(ids, span.EvidenceID)
				if span.SymbolMatchStatus == "RESOLVED" {
					matchedSymbols++
				}
				if span.SnapshotMatchStatus != "RESOLVED" {
					unresolvedSnapshots++
				}
			}
			addEvidence(ids...)
			succeeded++
			if err := record("RUNTIME_TRACE_LIST", "Collect spans correlated to the exact reported Trace ID.", "SUCCEEDED",
				map[string]any{"trace_id_provided": anchors.TraceID != "", "service_filter_used": false, "limit": maxTraceResults},
				map[string]any{"count": len(page.Items), "evidence_ids": ids, "symbol_linked_spans": matchedSymbols, "unresolved_snapshot_spans": unresolvedSnapshots}, began); err != nil {
				return RunResult{}, err
			}
		}
	}

	if anchors.LogIndex == "" {
		if err := runSkipped("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", "LOG_INDEX_AND_TIME_WINDOW_NOT_PROVIDED", map[string]any{}); err != nil {
			return RunResult{}, err
		}
	} else if s.logs == nil {
		result.Warnings = append(result.Warnings, "Elasticsearch log connector is not configured.")
		if err := runBlocked("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", "LOG_SEARCH_CONNECTOR_NOT_CONFIGURED", map[string]any{"index": anchors.LogIndex}); err != nil {
			return RunResult{}, err
		}
	} else if runCtx.Err() != nil {
		result.Warnings = append(result.Warnings, "Run duration budget expired before log retrieval.")
		if err := runBlocked("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", "RUN_DURATION_BUDGET_EXHAUSTED", map[string]any{"index": anchors.LogIndex}); err != nil {
			return RunResult{}, err
		}
	} else if !queriesAvailable() {
		result.Warnings = append(result.Warnings, "Query budget was exhausted before log retrieval.")
		if err := runBlocked("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", "QUERY_BUDGET_EXHAUSTED", map[string]any{"index": anchors.LogIndex}); err != nil {
			return RunResult{}, err
		}
	} else {
		began := time.Now()
		bumpQuery()
		response, queryErr := s.logs.Search(runCtx, logsearch.SearchInput{
			ProjectID: item.ProjectID,
			Index: anchors.LogIndex,
			From: anchors.LogFrom,
			To: anchors.LogTo,
			RequestID: anchors.RequestID,
			TraceID: anchors.TraceID,
			BusinessID: anchors.BusinessID,
			Service: anchors.Service,
			CommitSHA: anchors.CommitSHA,
			Environment: anchors.Environment,
			DeploymentID: anchors.DeploymentID,
			Limit: maxLogResults,
		})
		if queryErr != nil {
			status, code := failureStatus(runCtx, queryErr)
			result.Warnings = append(result.Warnings, "Log retrieval did not complete: "+code)
			if err := record("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", status,
				map[string]any{"index": anchors.LogIndex, "from": anchors.LogFrom, "to": anchors.LogTo},
				map[string]any{"reason_code": code}, began); err != nil {
				return RunResult{}, err
			}
		} else {
			ids := make([]string, 0, len(response.Events))
			for _, event := range response.Events {
				ids = append(ids, event.EvidenceID)
			}
			addEvidence(ids...)
			succeeded++
			if err := record("LOG_SEARCH", "Collect redacted log events within an explicit index and time window.", "SUCCEEDED",
				map[string]any{"index": anchors.LogIndex, "from": anchors.LogFrom, "to": anchors.LogTo, "limit": maxLogResults},
				map[string]any{"took_ms": response.Took, "timed_out": response.TimedOut, "total": response.Total, "returned": len(response.Events), "evidence_ids": ids}, began); err != nil {
				return RunResult{}, err
			}
		}
	}

	if anchors.RepositoryID == "" {
		if err := runSkipped("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "REPOSITORY_COMMIT_AND_SYMBOL_ANCHORS_NOT_PROVIDED", map[string]any{}); err != nil {
			return RunResult{}, err
		}
	} else if s.repositories == nil {
		result.Warnings = append(result.Warnings, "Repository registry lookup is not configured; project scope cannot be verified.")
		if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "REPOSITORY_SCOPE_VERIFICATION_NOT_CONFIGURED", map[string]any{"repository_id": anchors.RepositoryID}); err != nil {
			return RunResult{}, err
		}
	} else if runCtx.Err() != nil {
		result.Warnings = append(result.Warnings, "Run duration budget expired before code graph retrieval.")
		if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "RUN_DURATION_BUDGET_EXHAUSTED", map[string]any{"repository_id": anchors.RepositoryID}); err != nil {
			return RunResult{}, err
		}
	} else if !queriesAvailable() {
		result.Warnings = append(result.Warnings, "Query budget was exhausted before code graph retrieval.")
		if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "QUERY_BUDGET_EXHAUSTED", map[string]any{"repository_id": anchors.RepositoryID}); err != nil {
			return RunResult{}, err
		}
	} else {
		repo, lookupErr := s.repositories.GetByID(runCtx, anchors.RepositoryID)
		if lookupErr != nil {
			result.Warnings = append(result.Warnings, "Repository scope could not be verified.")
			if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "REPOSITORY_NOT_FOUND_OR_UNAVAILABLE", map[string]any{"repository_id": anchors.RepositoryID}); err != nil {
				return RunResult{}, err
			}
		} else if repo.ProjectID != item.ProjectID {
			result.Warnings = append(result.Warnings, "The supplied repository belongs to another project; code retrieval was refused.")
			if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "REPOSITORY_PROJECT_MISMATCH", map[string]any{"repository_id": anchors.RepositoryID}); err != nil {
				return RunResult{}, err
			}
		} else if s.code == nil {
			result.Warnings = append(result.Warnings, "Static code graph connector is not configured.")
			if err := runBlocked("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "CODE_GRAPH_NOT_CONFIGURED", map[string]any{"repository_id": anchors.RepositoryID, "commit_sha": anchors.CommitSHA}); err != nil {
				return RunResult{}, err
			}
		} else {
			began := time.Now()
			bumpQuery()
			chain, queryErr := s.code.TraceCallChain(runCtx, anchors.RepositoryID, anchors.CommitSHA, anchors.SymbolKey, 6, 50)
			if queryErr != nil {
				status, code := failureStatus(runCtx, queryErr)
				result.Warnings = append(result.Warnings, "Static call-chain retrieval did not complete: "+code)
				if err := record("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", status,
					map[string]any{"repository_id": anchors.RepositoryID, "commit_sha": anchors.CommitSHA, "symbol_key": anchors.SymbolKey, "max_depth": 6, "max_nodes": 50},
					map[string]any{"reason_code": code}, began); err != nil {
					return RunResult{}, err
				}
			} else {
				succeeded++
				if err := record("CODE_CALL_CHAIN", "Trace a bounded static call chain at an exact commit.", "SUCCEEDED",
					map[string]any{"repository_id": anchors.RepositoryID, "commit_sha": anchors.CommitSHA, "symbol_key": anchors.SymbolKey, "max_depth": 6, "max_nodes": 50},
					map[string]any{"root_symbol": chain.Root.QualifiedName, "root_path": chain.Root.Path, "node_count": len(chain.Nodes), "edge_count": len(chain.Edges), "truncated": chain.Truncated}, began); err != nil {
					return RunResult{}, err
				}

				paths := uniqueSourcePaths(chain)
				if len(paths) == 0 {
					if err := runSkipped("CODE_FILE_READ", "Capture redacted source evidence for files in the bounded call chain.", "CALL_CHAIN_HAS_NO_SOURCE_PATHS", map[string]any{"commit_sha": anchors.CommitSHA}); err != nil {
						return RunResult{}, err
					}
				} else if s.source == nil {
					result.Warnings = append(result.Warnings, "Read-only source reader is not configured; source files were not captured.")
					if err := runSkipped("CODE_FILE_READ", "Capture redacted source evidence for files in the bounded call chain.", "SOURCE_READER_NOT_CONFIGURED", map[string]any{"candidate_files": paths}); err != nil {
						return RunResult{}, err
					}
				} else {
					if len(paths) > maxSourceFiles {
						paths = paths[:maxSourceFiles]
					}
					for _, path := range paths {
						if runCtx.Err() != nil {
							result.Warnings = append(result.Warnings, "Run duration budget expired before all source files were captured.")
							break
						}
						if !queriesAvailable() {
							result.Warnings = append(result.Warnings, "Query budget was exhausted before all source files were captured.")
							if err := runBlocked("CODE_FILE_READ", "Capture redacted source evidence for a call-chain file.", "QUERY_BUDGET_EXHAUSTED", map[string]any{"path": path}); err != nil {
								return RunResult{}, err
							}
							break
						}
						fileStart := time.Now()
						bumpQuery()
						file, readErr := s.source.ReadFile(runCtx, anchors.RepositoryID, anchors.CommitSHA, path)
						if readErr != nil {
							status, code := failureStatus(runCtx, readErr)
							result.Warnings = append(result.Warnings, "A call-chain source file could not be captured: "+code)
							if err := record("CODE_FILE_READ", "Capture redacted source evidence for a call-chain file.", status,
								map[string]any{"path": path, "commit_sha": anchors.CommitSHA},
								map[string]any{"reason_code": code}, fileStart); err != nil {
								return RunResult{}, err
							}
							continue
						}
						addEvidence(file.EvidenceID)
						succeeded++
						if err := record("CODE_FILE_READ", "Capture redacted source evidence for a call-chain file.", "SUCCEEDED",
							map[string]any{"path": file.Path, "commit_sha": file.CommitSHA},
							map[string]any{"evidence_id": file.EvidenceID, "path": file.Path, "blob_sha": file.BlobSHA, "content_sha256": file.ContentSHA256, "size_bytes": file.SizeBytes, "redacted": file.Redacted}, fileStart); err != nil {
							return RunResult{}, err
						}
					}
				}
			}
		}
	}

	result.CompletedAt = time.Now().UTC()
	result.Budget.TokensUsed = 0
	if succeeded > 0 {
		result.Status = "INCONCLUSIVE"
		result.Summary = "Evidence collection completed. Causal analysis was not performed; collected evidence must be assessed against explicit hypotheses."
	} else {
		result.Status = "BLOCKED"
		result.Summary = "No evidence source completed successfully. The investigation remains unknown; review the recorded skipped and blocked steps."
	}
	if result.Budget.QueriesUsed == 0 {
		result.Warnings = append(result.Warnings, "No source query was executed because the investigation does not contain sufficient explicit anchors or connectors.")
	}

	finalKind := investigationevent.EventInvestigationRunInconclusive
	if result.Status == "BLOCKED" {
		finalKind = investigationevent.EventInvestigationRunBlocked
	}
	finalPayload, _ := json.Marshal(map[string]any{
		"status": result.Status,
		"run_id": runID,
		"causal_conclusion": result.CausalConclusion,
		"query_count": result.Budget.QueriesUsed,
		"evidence_count": len(result.EvidenceIDs),
		"warnings": result.Warnings,
	})
	if _, err := s.events.Append(ctx, investigationID, finalKind, investigationevent.ActorSystem,
		"bounded-orchestrator", requestID, runID, finalPayload); err != nil {
		return RunResult{}, fmt.Errorf("append investigation run completion event: %w", err)
	}
	return result, nil
}

func (s *Service) ListSteps(ctx context.Context, investigationID, runID string, limit int) ([]Step, error) {
	if !s.Enabled() {
		return nil, ErrUnavailable
	}
	investigationID = strings.TrimSpace(investigationID)
	if !isUUID(investigationID) || (runID != "" && !isUUID(runID)) || limit < 1 || limit > 100 {
		return nil, ErrInvalidInput
	}
	if _, err := s.investigations.GetByID(ctx, investigationID); err != nil {
		return nil, err
	}
	return s.steps.ListSteps(ctx, investigationID, runID, limit)
}

func failureStatus(runCtx context.Context, err error) (string, string) {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return "TIMED_OUT", "SOURCE_DEADLINE_EXCEEDED"
	}
	if errors.Is(err, context.Canceled) || errors.Is(runCtx.Err(), context.Canceled) {
		return "TIMED_OUT", "SOURCE_REQUEST_CANCELLED"
	}
	return "FAILED", "SOURCE_QUERY_FAILED"
}

func uniqueSourcePaths(chain codegraph.CallChain) []string {
	out := make([]string, 0, maxSourceFiles+1)
	seen := make(map[string]struct{})
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if _, ok := seen[path]; ok {
			return
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	add(chain.Root.Path)
	for _, node := range chain.Nodes {
		add(node.Path)
	}
	return out
}

func normalizeBudget(b investigation.Budget) investigation.Budget {
	if b.MaxQueries == 0 {
		b.MaxQueries = 20
	}
	if b.MaxTokens == 0 {
		b.MaxTokens = 30000
	}
	if b.MaxDurationSeconds == 0 {
		b.MaxDurationSeconds = 600
	}
	return b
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

func newUUID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32], nil
}
