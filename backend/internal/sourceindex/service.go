package sourceindex

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/codeindex"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

var (
	ErrNotReady       = errors.New("source index service is not ready")
	ErrInvalid        = errors.New("invalid source index request")
	ErrNoSourceFiles  = errors.New("no supported source files found at the requested commit")
)

const (
	defaultMaxFiles = 100
	maxFilesLimit   = 300
	maxTotalBytes   = 32 << 20
)

type RepositoryLookup interface {
	GetByID(ctx context.Context, id string) (repository.Repository, error)
}

type TreeReader interface {
	ListFiles(ctx context.Context, repositoryID, commitSHA string, maxEntries int) (gitreadonly.TreeSnapshot, error)
}

type FileReader interface {
	ReadFile(ctx context.Context, repositoryID, commitSHA, filePath string) (gitreadonly.FileSnapshot, error)
}

type IndexRecorder interface {
	CreateCodeIndex(ctx context.Context, repositoryID, commitSHA, treeSHA string, result codeindex.Result) (string, error)
}

type Service struct {
	repositories RepositoryLookup
	tree         TreeReader
	files        FileReader
	recorder     IndexRecorder
}

type Response struct {
	SnapshotID    string
	RepositoryID  string
	CommitSHA     string
	TreeSHA       string
	ParserVersion string
	TypeCheckedPackages int
	Status        string
	FilesFound    int
	FilesIndexed  int
	Symbols       int
	Edges         int
	Truncated     bool
	Warnings      []string
}

func NewService(repositories RepositoryLookup, tree TreeReader, files FileReader, recorder IndexRecorder) *Service {
	return &Service{repositories: repositories, tree: tree, files: files, recorder: recorder}
}

// Index creates a bounded structural index from one exact commit. It never
// performs network access, checks out a branch, or executes repository code.
func (s *Service) Index(ctx context.Context, repositoryID, commitSHA string, maxFiles int) (Response, error) {
	if s == nil || s.repositories == nil || s.tree == nil || s.files == nil || s.recorder == nil {
		return Response{}, ErrNotReady
	}
	if maxFiles == 0 {
		maxFiles = defaultMaxFiles
	}
	if maxFiles < 1 || maxFiles > maxFilesLimit {
		return Response{}, ErrInvalid
	}
	registered, err := s.repositories.GetByID(ctx, repositoryID)
	if err != nil {
		return Response{}, err
	}
	if registered.AccessMode != "READ_ONLY" {
		return Response{}, ErrInvalid
	}

	// Inspect at most 1,000 tree entries even when the requested commit belongs
	// to a very large monorepo. This is a deliberate first-release safety cap.
	tree, err := s.tree.ListFiles(ctx, registered.ID, commitSHA, 1000)
	if err != nil {
		return Response{}, err
	}
	sourcePaths := make([]string, 0)
	for _, filePath := range tree.Paths {
		if supportedSourcePath(filePath) {
			sourcePaths = append(sourcePaths, filePath)
		}
	}
	filesFound := len(sourcePaths)
	truncated := tree.Truncated
	if len(sourcePaths) > maxFiles {
		sourcePaths = sourcePaths[:maxFiles]
		truncated = true
	}
	if len(sourcePaths) == 0 {
		return Response{}, ErrNoSourceFiles
	}

	inputs := make([]codeindex.SourceFile, 0, len(sourcePaths))
	warnings := make([]string, 0)
	totalBytes := 0
	modulePath := ""
	if goMod, readErr := s.files.ReadFile(ctx, registered.ID, tree.CommitSHA, "go.mod"); readErr == nil {
		if len(goMod.Content) <= 256<<10 {
			totalBytes += len(goMod.Content)
			modulePath = codeindex.ParseModulePath(goMod.Content)
		} else {
			warnings = append(warnings, "go.mod exceeds 256 KiB; Go type resolution skipped")
		}
	}
	partial := truncated
	for _, filePath := range sourcePaths {
		snapshot, readErr := s.files.ReadFile(ctx, registered.ID, tree.CommitSHA, filePath)
		if readErr != nil {
			partial = true
			warnings = append(warnings, filePath+": source read skipped: "+boundedError(readErr.Error()))
			continue
		}
		if totalBytes+len(snapshot.Content) > maxTotalBytes {
			partial = true
			warnings = append(warnings, "aggregate source size limit reached; remaining files skipped")
			break
		}
		totalBytes += len(snapshot.Content)
		inputs = append(inputs, codeindex.SourceFile{
			Path: snapshot.Path, BlobSHA: snapshot.BlobSHA,
			ContentSHA256: snapshot.ContentSHA256, Content: snapshot.Content,
		})
	}
	if len(inputs) == 0 {
		return Response{}, ErrNoSourceFiles
	}
	if modulePath == "" {
		for _, input := range inputs {
			if strings.EqualFold(path.Ext(input.Path), ".go") {
				warnings = append(warnings, "go.mod module path not found; Go type-aware call resolution skipped")
				break
			}
		}
	}

	var result codeindex.Result
	if modulePath != "" && !partial {
		result = codeindex.AnalyzeWithModule(inputs, modulePath)
	} else {
		result = codeindex.Analyze(inputs)
		if modulePath != "" && partial {
			warnings = append(warnings, "Go type-aware call resolution skipped because the source snapshot is incomplete")
		}
	}
	result.Partial = result.Partial || partial
	if truncated {
		warnings = append(warnings, "repository tree or source file count truncated by the configured safety limit")
	}
	result.Warnings = append(result.Warnings, warnings...)
	if len(result.Warnings) > 50 {
		result.Warnings = result.Warnings[:50]
		result.Partial = true
	}

	snapshotID, err := s.recorder.CreateCodeIndex(ctx, registered.ID, tree.CommitSHA, tree.TreeSHA, result)
	if err != nil {
		return Response{}, err
	}
	status := "INDEXED"
	if result.Partial {
		status = "PARTIAL"
	}
	return Response{
		SnapshotID: snapshotID, RepositoryID: registered.ID, CommitSHA: tree.CommitSHA,
		TreeSHA: tree.TreeSHA, ParserVersion: result.ParserVersion,
		TypeCheckedPackages: result.TypeCheckedPackages, Status: status,
		FilesFound: filesFound, FilesIndexed: len(result.Files),
		Symbols: len(result.Symbols), Edges: len(result.Edges),
		Truncated: truncated, Warnings: result.Warnings,
	}, nil
}

func supportedSourcePath(filePath string) bool {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".go", ".vue", ".ts", ".tsx", ".js", ".jsx", ".proto":
		return true
	default:
		return false
	}
}

func boundedError(message string) string {
	message = strings.ReplaceAll(message, "\n", " ")
	message = strings.ReplaceAll(message, "\r", " ")
	if len(message) > 180 {
		message = message[:180]
	}
	return message
}

// IsNotFound is provided for API adapters that need to map registry errors.
func IsNotFound(err error) bool {
	return errors.Is(err, repository.ErrNotFound)
}
