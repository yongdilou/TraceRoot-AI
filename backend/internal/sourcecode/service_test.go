package sourcecode

import (
	"context"
	"errors"
	"testing"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/gitreadonly"
	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

const testRepoID = "e9428888-122b-4c91-b2c5-7e4f2e7f4c11"

type repositoryLookupStub struct {
	item repository.Repository
	err error
}
func (s repositoryLookupStub) GetByID(context.Context, string) (repository.Repository, error) {
	return s.item, s.err
}

type fileReaderStub struct {
	snapshot gitreadonly.FileSnapshot
	err error
}
func (s fileReaderStub) ReadFile(context.Context, string, string, string) (gitreadonly.FileSnapshot, error) {
	return s.snapshot, s.err
}

type evidenceRecorderStub struct {
	projectID string
	content string
	calls int
}
func (s *evidenceRecorderStub) CreateGitBlobEvidence(_ context.Context, projectID string, _ gitreadonly.FileSnapshot, content string) (string, error) {
	s.projectID = projectID
	s.content = content
	s.calls++
	return "evidence-123", nil
}

func TestReadFileRequiresRegisteredRepositoryAndPersistsRedactedEvidence(t *testing.T) {
	const projectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	snapshot := gitreadonly.FileSnapshot{
		RepositoryID: testRepoID,
		CommitSHA: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Path: "config/app.go",
		BlobSHA: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		ContentSHA256: "original-hash",
		SizeBytes: 64,
		Content: []byte("const apiKey = \"ghp_abcdefghijklmnopqrstuvwxyz0123456789\"\n"),
	}
	recorder := &evidenceRecorderStub{}
	service := NewService(
		repositoryLookupStub{item: repository.Repository{ID: testRepoID, ProjectID: projectID}},
		fileReaderStub{snapshot: snapshot},
		recorder,
	)
	result, err := service.ReadFile(context.Background(), testRepoID, snapshot.CommitSHA, snapshot.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Redacted || result.Content == string(snapshot.Content) {
		t.Fatalf("expected redacted content, got %#v", result)
	}
	if recorder.calls != 1 || recorder.projectID != projectID || recorder.content != result.Content {
		t.Fatalf("evidence was not persisted with project scope: %#v", recorder)
	}
	if result.ContentSHA256 != snapshot.ContentSHA256 {
		t.Fatal("original source hash must remain the evidence anchor")
	}
}

func TestReadFileRejectsUnregisteredRepository(t *testing.T) {
	recorder := &evidenceRecorderStub{}
	service := NewService(
		repositoryLookupStub{err: repository.ErrNotFound},
		fileReaderStub{},
		recorder,
	)
	_, err := service.ReadFile(context.Background(), testRepoID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "main.go")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected repository not found, got %v", err)
	}
	if recorder.calls != 0 {
		t.Fatal("must not read or persist evidence for an unregistered repository")
	}
}

func TestReadFileRejectsBinaryContent(t *testing.T) {
	snapshot := gitreadonly.FileSnapshot{
		RepositoryID: testRepoID,
		Content: []byte{0xff, 0xfe, 0xfd},
	}
	recorder := &evidenceRecorderStub{}
	service := NewService(
		repositoryLookupStub{item: repository.Repository{ID: testRepoID, ProjectID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"}},
		fileReaderStub{snapshot: snapshot},
		recorder,
	)
	_, err := service.ReadFile(context.Background(), testRepoID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "image.png")
	if !errors.Is(err, ErrBinaryFile) {
		t.Fatalf("expected ErrBinaryFile, got %v", err)
	}
	if recorder.calls != 0 {
		t.Fatal("binary files must not be persisted by the text code reader")
	}
}
