package codegraph

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

var (
	ErrSnapshotNotFound = errors.New("code snapshot not found")
	ErrSymbolNotFound   = errors.New("code symbol not found")
	ErrInvalidQuery     = errors.New("invalid code graph query")
)

var fullCommitPattern = regexp.MustCompile("^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$")

type RepositoryLookup interface {
	GetByID(ctx context.Context, id string) (repository.Repository, error)
}

type Store interface {
	GetSnapshotSummary(ctx context.Context, repositoryID, commitSHA string) (SnapshotSummary, error)
	ListSymbols(ctx context.Context, repositoryID, commitSHA, query, kind string, limit, offset int) ([]Symbol, int, error)
	ListEdges(ctx context.Context, repositoryID, commitSHA, relationType, resolution string, limit, offset int) ([]Edge, int, error)
	TraceCallChain(ctx context.Context, repositoryID, commitSHA, symbolKey string, maxDepth, maxNodes int) (CallChain, error)
}

type Service struct {
	repositories RepositoryLookup
	store        Store
}

func NewService(repositories RepositoryLookup, store Store) *Service {
	return &Service{repositories: repositories, store: store}
}

func (s *Service) GetSnapshot(ctx context.Context, repositoryID, commitSHA string) (SnapshotSummary, error) {
	if s == nil || s.repositories == nil || s.store == nil {
		return SnapshotSummary{}, ErrInvalidQuery
	}
	if !fullCommitPattern.MatchString(commitSHA) {
		return SnapshotSummary{}, ErrInvalidQuery
	}
	if _, err := s.repositories.GetByID(ctx, repositoryID); err != nil {
		return SnapshotSummary{}, err
	}
	return s.store.GetSnapshotSummary(ctx, repositoryID, strings.ToLower(commitSHA))
}

func (s *Service) FindSymbols(ctx context.Context, repositoryID, commitSHA, query, kind string, limit, offset int) (Page[Symbol], error) {
	if s == nil || s.repositories == nil || s.store == nil ||
		!fullCommitPattern.MatchString(commitSHA) || len(query) > 100 || len(kind) > 32 ||
		limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return Page[Symbol]{}, ErrInvalidQuery
	}
	if _, err := s.repositories.GetByID(ctx, repositoryID); err != nil {
		return Page[Symbol]{}, err
	}
	query = strings.TrimSpace(query)
	kind = strings.ToUpper(strings.TrimSpace(kind))
	items, total, err := s.store.ListSymbols(ctx, repositoryID, strings.ToLower(commitSHA), query, kind, limit, offset)
	if err != nil {
		return Page[Symbol]{}, err
	}
	return Page[Symbol]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (s *Service) FindEdges(ctx context.Context, repositoryID, commitSHA, relationType, resolution string, limit, offset int) (Page[Edge], error) {
	if s == nil || s.repositories == nil || s.store == nil ||
		!fullCommitPattern.MatchString(commitSHA) || len(relationType) > 32 || len(resolution) > 32 ||
		limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return Page[Edge]{}, ErrInvalidQuery
	}
	if _, err := s.repositories.GetByID(ctx, repositoryID); err != nil {
		return Page[Edge]{}, err
	}
	relationType = strings.ToUpper(strings.TrimSpace(relationType))
	resolution = strings.ToUpper(strings.TrimSpace(resolution))
	if relationType != "" && relationType != "IMPORTS" && relationType != "CALLS" && relationType != "DECLARES_ROUTE" && relationType != "ROUTE_HANDLES" && relationType != "CALLS_API" && relationType != "MATCHES_ROUTE" && relationType != "EXECUTES_SQL" && relationType != "DECLARES_GRPC_SERVER_RPC" &&
		relationType != "DECLARES_GRPC_CLIENT_RPC" && relationType != "DECLARES_PROTO_RPC" &&
		relationType != "RPC_REQUEST" && relationType != "RPC_RESPONSE" && relationType != "IMPORTS_PROTO" && relationType != "ROUTES_TO_COMPONENT" && relationType != "DECLARES_API_CALL" && relationType != "CALLS_FRONTEND_FUNCTION" && relationType != "DECLARES_FUNCTION" {
		return Page[Edge]{}, ErrInvalidQuery
	}
	if resolution != "" && resolution != "RESOLVED" && resolution != "UNRESOLVED" && resolution != "AMBIGUOUS" {
		return Page[Edge]{}, ErrInvalidQuery
	}
	items, total, err := s.store.ListEdges(ctx, repositoryID, strings.ToLower(commitSHA), relationType, resolution, limit, offset)
	if err != nil {
		return Page[Edge]{}, err
	}
	return Page[Edge]{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

func (s *Service) TraceCallChain(ctx context.Context, repositoryID, commitSHA, symbolKey string, maxDepth, maxNodes int) (CallChain, error) {
	if s == nil || s.repositories == nil || s.store == nil ||
		!fullCommitPattern.MatchString(commitSHA) ||
		strings.TrimSpace(symbolKey) == "" || len(symbolKey) > 512 ||
		maxDepth < 1 || maxDepth > 12 || maxNodes < 2 || maxNodes > 200 {
		return CallChain{}, ErrInvalidQuery
	}
	if _, err := s.repositories.GetByID(ctx, repositoryID); err != nil {
		return CallChain{}, err
	}
	return s.store.TraceCallChain(ctx, repositoryID, strings.ToLower(commitSHA), strings.TrimSpace(symbolKey), maxDepth, maxNodes)
}
