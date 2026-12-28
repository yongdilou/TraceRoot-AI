package gitreadonly

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListFilesReturnsPathsForPinnedCommit(t *testing.T) {
	root, firstCommit, _, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := client.ListFiles(context.Background(), testRepositoryID, firstCommit, 10)
	if err != nil {
		t.Fatal(err)
	}
	if tree.CommitSHA != firstCommit || len(tree.TreeSHA) != 40 {
		t.Fatalf("unexpected commit/tree identity: %#v", tree)
	}
	if len(tree.Paths) != 1 || tree.Paths[0] != "internal/handler.go" {
		t.Fatalf("unexpected paths: %#v", tree.Paths)
	}
}

func TestListFilesHonorsMaxEntries(t *testing.T) {
	root, _, commit, repoDir := newTestMirror(t)
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		if err := osWriteFileForTreeTest(repoDir, name, "package sample\n"); err != nil {
			t.Fatal(err)
		}
		gitTestCommand(t, repoDir, "add", name)
	}
	gitTestCommand(t, repoDir, "commit", "-qm", "add files")
	commit = gitTestCommand(t, repoDir, "rev-parse", "HEAD")
	client, err := NewClient(root, "git", 1024)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := client.ListFiles(context.Background(), testRepositoryID, commit, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !tree.Truncated || len(tree.Paths) != 2 {
		t.Fatalf("expected bounded/truncated listing, got %#v", tree)
	}
}

func osWriteFileForTreeTest(root, name, value string) error {
	return os.WriteFile(filepath.Join(root, name), []byte(value), 0o600)
}

func TestListFilesRejectsSymbolicCommit(t *testing.T) {
	root, _, _, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ListFiles(context.Background(), testRepositoryID, "HEAD", 10); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("expected full SHA validation, got %v", err)
	}
}
