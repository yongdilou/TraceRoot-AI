package sourcecode

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"unicode/utf8"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

var (
	ErrNotReady  = errors.New("source code reader is not ready")
	ErrBinaryFile = errors.New("binary or non-UTF-8 files are not exposed by the code reader")
)

var (
	privateKeyPattern = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	credentialPattern = regexp.MustCompile(`(?i)((?:password|passwd|secret|client_secret|api[_-]?key|access[_-]?token)\s*[:=]\s*["'])([^"'
]{6,})(["'])`)
	bearerPattern = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/-]{12,}`)
	githubTokenPattern = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9_]{20,}\b`)
)

type RepositoryLookup interface {
	GetByID(ctx context.Context, id string) (repository.Repository, error)
}

type FileReader interface {
	ReadFile(ctx context.Context, repositoryID, commitSHA, filePath string) (gitreadonly.FileSnapshot, error)
}

type EvidenceRecorder interface {
	CreateGitBlobEvidence(ctx context.Context, projectID string, snapshot gitreadonly.FileSnapshot, redactedContent string) (string, error)
}

type Service struct {
	repositories RepositoryLookup
	reader       FileReader
	evidence     EvidenceRecorder
}

type File struct {
	EvidenceID     string `json:"evidence_id"`
	RepositoryID   string `json:"repository_id"`
	CommitSHA      string `json:"commit_sha"`
	Path           string `json:"path"`
	BlobSHA        string `json:"blob_sha"`
	ContentSHA256  string `json:"content_sha256"`
	SizeBytes      int64  `json:"size_bytes"`
	Redacted       bool   `json:"redacted"`
	Content        string `json:"content"`
}

func NewService(repositories RepositoryLookup, reader FileReader, evidence EvidenceRecorder) *Service {
	return &Service{repositories: repositories, reader: reader, evidence: evidence}
}

func (s *Service) ReadFile(ctx context.Context, repositoryID, commitSHA, filePath string) (File, error) {
	if s == nil || s.repositories == nil || s.reader == nil || s.evidence == nil {
		return File{}, ErrNotReady
	}
	registered, err := s.repositories.GetByID(ctx, repositoryID)
	if err != nil {
		return File{}, err
	}
	snapshot, err := s.reader.ReadFile(ctx, registered.ID, commitSHA, filePath)
	if err != nil {
		return File{}, err
	}
	if !utf8.Valid(snapshot.Content) || bytes.IndexByte(snapshot.Content, 0) >= 0 {
		return File{}, ErrBinaryFile
	}
	content := redactSource(string(snapshot.Content))
	evidenceID, err := s.evidence.CreateGitBlobEvidence(ctx, registered.ProjectID, snapshot, content)
	if err != nil {
		return File{}, err
	}
	return File{
		EvidenceID: evidenceID,
		RepositoryID: snapshot.RepositoryID,
		CommitSHA: snapshot.CommitSHA,
		Path: snapshot.Path,
		BlobSHA: snapshot.BlobSHA,
		ContentSHA256: snapshot.ContentSHA256,
		SizeBytes: snapshot.SizeBytes,
		Redacted: content != string(snapshot.Content),
		Content: content,
	}, nil
}

func redactSource(content string) string {
	redacted := privateKeyPattern.ReplaceAllString(content, "[REDACTED PRIVATE KEY]")
	redacted = credentialPattern.ReplaceAllString(redacted, "${1}[REDACTED]${3}")
	redacted = bearerPattern.ReplaceAllString(redacted, "${1}[REDACTED]")
	redacted = githubTokenPattern.ReplaceAllString(redacted, "[REDACTED GITHUB TOKEN]")
	return redacted
}
