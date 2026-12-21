package codeimpact

import (
	"context"
	"errors"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/deploymentbaseline"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
)

const projectID = "123e4567-e89b-12d3-a456-426614174000"
const repositoryID = "123e4567-e89b-12d3-a456-426614174001"
const baselineSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const candidateSHA = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

type baselineStub struct {
	record deploymentbaseline.Record
	err    error
}

func (s baselineStub) Latest(context.Context, string, string, string) (deploymentbaseline.Record, error) {
	return s.record, s.err
}

type gitStub struct {
	ancestry  string
	paths     []gitreadonly.ChangedPath
	truncated bool
	err       error
	calls     int
}

func (s *gitStub) CheckAncestry(context.Context, string, string, string) (string, error) {
	return s.ancestry, s.err
}

func (s *gitStub) DiffPaths(context.Context, string, string, string, int) ([]gitreadonly.ChangedPath, bool, error) {
	s.calls++
	return s.paths, s.truncated, s.err
}

type impactStoreStub struct {
	files          []FileChange
	impacts        []Impact
	callGraphs     []CallGraph
	called         bool
	graphCalled    bool
	graphTruncated bool
}

func (s *impactStoreStub) AnalyzeChangedPaths(context.Context, string, string, string, string, []gitreadonly.ChangedPath) ([]FileChange, []Impact, bool, error) {
	s.called = true
	return s.files, s.impacts, false, nil
}

func (s *impactStoreStub) AnalyzeCallGraph(context.Context, string, string, string, string, []gitreadonly.ChangedPath, int, int, int) ([]CallGraph, bool, error) {
	s.graphCalled = true
	return s.callGraphs, s.graphTruncated, nil
}

func newService(status string) *Service {
	return NewService(
		baselineStub{record: deploymentbaseline.Record{CommitSHA: baselineSHA, RepositoryName: "orders", TrustStatus: "ANONYMOUS_DECLARATION"}},
		&gitStub{ancestry: status, paths: []gitreadonly.ChangedPath{{Path: "internal/order.go", ChangeType: "M"}}},
		&impactStoreStub{
			files: []FileChange{{Path: "internal/order.go"}},
			impacts: []Impact{{SubjectKind: "CLAIM", ImpactStatus: "POTENTIALLY_AFFECTED"}},
			callGraphs: []CallGraph{
				{SnapshotSide: "BASELINE", AnalysisStatus: "ANALYZED", NodeCount: 2, EdgeCount: 1},
				{SnapshotSide: "CANDIDATE", AnalysisStatus: "ANALYZED", NodeCount: 1, EdgeCount: 0},
			},
		},
	)
}

func TestAnalyzeOnlyProducesImpactForDescendant(t *testing.T) {
	service := newService(gitreadonly.AncestryAncestor)
	report, err := service.Analyze(context.Background(), Input{
		ProjectID: projectID, RepositoryID: repositoryID, Environment: "PRODUCTION", CandidateCommitSHA: candidateSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.AnalysisStatus != "ANALYZED" || report.ImpactCount != 1 ||
		report.BaselineTrustStatus != "ANONYMOUS_DECLARATION" ||
		len(report.CallGraphs) != 2 || report.GraphNodeCount != 3 || report.GraphEdgeCount != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestAnalyzePropagatesGraphTruncation(t *testing.T) {
	baseline := baselineStub{record: deploymentbaseline.Record{CommitSHA: baselineSHA}}
	git := &gitStub{ancestry: gitreadonly.AncestryAncestor, paths: []gitreadonly.ChangedPath{{Path: "internal/order.go", ChangeType: "M"}}}
	store := &impactStoreStub{graphTruncated: true}
	service := NewService(baseline, git, store)

	report, err := service.Analyze(context.Background(), Input{
		ProjectID: projectID, RepositoryID: repositoryID, Environment: "prod", CandidateCommitSHA: candidateSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Truncated || !report.GraphTruncated || report.AnalysisStatus != "ANALYZED_TRUNCATED" {
		t.Fatalf("graph truncation must be disclosed: %+v", report)
	}
}

func TestAnalyzeDoesNotDiffDivergedOrUnknownHistory(t *testing.T) {
	for _, status := range []string{gitreadonly.AncestryNotAncestor, gitreadonly.AncestryUnknown} {
		t.Run(status, func(t *testing.T) {
			git := &gitStub{ancestry: status}
			store := &impactStoreStub{}
			service := NewService(
				baselineStub{record: deploymentbaseline.Record{CommitSHA: baselineSHA}},
				git, store,
			)
			report, err := service.Analyze(context.Background(), Input{
				ProjectID: projectID, RepositoryID: repositoryID, Environment: "prod", CandidateCommitSHA: candidateSHA,
			})
			if err != nil {
				t.Fatal(err)
			}
			if git.calls != 0 || store.called || store.graphCalled ||
				len(report.Files) != 0 || len(report.Impacts) != 0 || len(report.CallGraphs) != 0 {
				t.Fatalf("unknown/diverged history must not be diffed: %+v", report)
			}
		})
	}
}

func TestAnalyzeNotFoundBaseline(t *testing.T) {
	service := NewService(baselineStub{err: deploymentbaseline.ErrNotFound}, &gitStub{}, &impactStoreStub{})
	_, err := service.Analyze(context.Background(), Input{
		ProjectID: projectID, RepositoryID: repositoryID, Environment: "prod", CandidateCommitSHA: candidateSHA,
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestAnalyzeRejectsInvalidSHA(t *testing.T) {
	service := newService(gitreadonly.AncestryAncestor)
	_, err := service.Analyze(context.Background(), Input{
		ProjectID: projectID, RepositoryID: repositoryID, Environment: "prod", CandidateCommitSHA: "HEAD",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
}
