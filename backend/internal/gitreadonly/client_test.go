package gitreadonly

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testRepositoryID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"

func gitTestCommand(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=TraceRoot Test",
		"GIT_AUTHOR_EMAIL=traceroot-test@example.invalid",
		"GIT_COMMITTER_NAME=TraceRoot Test",
		"GIT_COMMITTER_EMAIL=traceroot-test@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil { t.Fatalf("git %v failed: %v: %s", args, err, out) }
	return strings.TrimSpace(string(out))
}

func newTestMirror(t *testing.T) (string, string, string, string) {
	t.Helper()
	root := t.TempDir()
	repoDir := filepath.Join(root, testRepositoryID)
	if err := os.MkdirAll(repoDir, 0o700); err != nil { t.Fatal(err) }
	gitTestCommand(t, repoDir, "init", "-q")
	gitTestCommand(t, repoDir, "config", "user.name", "TraceRoot Test")
	gitTestCommand(t, repoDir, "config", "user.email", "traceroot-test@example.invalid")
	filePath := filepath.Join(repoDir, "internal", "handler.go")
	if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filePath, []byte("package internal\n// version one\n"), 0o600); err != nil { t.Fatal(err) }
	gitTestCommand(t, repoDir, "add", "internal/handler.go")
	gitTestCommand(t, repoDir, "commit", "-qm", "first version")
	firstCommit := gitTestCommand(t, repoDir, "rev-parse", "HEAD")
	if err := os.WriteFile(filePath, []byte("package internal\n// version two\n"), 0o600); err != nil { t.Fatal(err) }
	gitTestCommand(t, repoDir, "add", "internal/handler.go")
	gitTestCommand(t, repoDir, "commit", "-qm", "second version")
	secondCommit := gitTestCommand(t, repoDir, "rev-parse", "HEAD")
	return root, firstCommit, secondCommit, repoDir
}

func TestReadFileIsPinnedToCommit(t *testing.T) {
	root, firstCommit, secondCommit, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil { t.Fatal(err) }

	first, err := client.ReadFile(context.Background(), testRepositoryID, firstCommit, "internal/handler.go")
	if err != nil { t.Fatal(err) }
	second, err := client.ReadFile(context.Background(), testRepositoryID, secondCommit, "internal/handler.go")
	if err != nil { t.Fatal(err) }
	if !strings.Contains(string(first.Content), "version one") { t.Fatalf("old commit returned wrong content: %s", first.Content) }
	if !strings.Contains(string(second.Content), "version two") { t.Fatalf("new commit returned wrong content: %s", second.Content) }
	if first.BlobSHA == second.BlobSHA || first.ContentSHA256 == second.ContentSHA256 {
		t.Fatal("different source versions must have different content anchors")
	}
}

func TestReadFileRejectsUnsafeReferences(t *testing.T) {
	root, commit, _, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil { t.Fatal(err) }
	for _, filePath := range []string{"../outside", "/etc/passwd", "internal\\handler.go", "internal/../secret"} {
		if _, err := client.ReadFile(context.Background(), testRepositoryID, commit, filePath); err == nil {
			t.Fatalf("expected unsafe path %q to be rejected", filePath)
		}
	}
	if _, err := client.ReadFile(context.Background(), testRepositoryID, "HEAD", "internal/handler.go"); err == nil {
		t.Fatal("symbolic refs must not be accepted in place of a full commit SHA")
	}
}

func TestReadFileRejectsRepositorySymlinkEscape(t *testing.T) {
	root, commit, _, _ := newTestMirror(t)
	outside := t.TempDir()
	link := filepath.Join(root, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	if err := os.Symlink(outside, link); err != nil { t.Skipf("symlink unavailable: %v", err) }
	client, err := NewClient(root, "git", 1024)
	if err != nil { t.Fatal(err) }
	if _, err := client.ReadFile(context.Background(), "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", commit, "internal/handler.go"); err == nil {
		t.Fatal("repository symlink must not escape configured mirror root")
	}
}

func TestReadFileRejectsOversizedBlob(t *testing.T) {
	root, commit, _, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 8)
	if err != nil { t.Fatal(err) }
	if _, err := client.ReadFile(context.Background(), testRepositoryID, commit, "internal/handler.go"); err != ErrBlobTooLarge {
		t.Fatalf("expected oversized blob rejection, got %v", err)
	}
}

func TestReadFileSupportsBareMirrors(t *testing.T) {
	root:=t.TempDir()
	work:=t.TempDir()
	repoDir:=filepath.Join(work,"worktree")
	if err:=os.MkdirAll(repoDir,0o700);err!=nil{t.Fatal(err)}
	gitTestCommand(t,repoDir,"init","-q")
	gitTestCommand(t,repoDir,"config","user.name","TraceRoot Test")
	gitTestCommand(t,repoDir,"config","user.email","traceroot-test@example.invalid")
	if err:=os.WriteFile(filepath.Join(repoDir,"sample.go"),[]byte("package sample\n"),0o600);err!=nil{t.Fatal(err)}
	gitTestCommand(t,repoDir,"add","sample.go")
	gitTestCommand(t,repoDir,"commit","-qm","first")
	commit:=gitTestCommand(t,repoDir,"rev-parse","HEAD")
	bare:=filepath.Join(root,testRepositoryID)
	if err:=os.MkdirAll(bare,0o700);err!=nil{t.Fatal(err)}
	gitTestCommand(t,bare,"init","--bare","-q")
	gitTestCommand(t,repoDir,"remote","add","mirror",bare)
	gitTestCommand(t,repoDir,"push","mirror","HEAD:refs/heads/main")

	client,err:=NewClient(root,"git",1024)
	if err!=nil{t.Fatal(err)}
	snapshot,err:=client.ReadFile(context.Background(),testRepositoryID,commit,"sample.go")
	if err!=nil{t.Fatal(err)}
	if string(snapshot.Content)!="package sample\n"{t.Fatalf("unexpected bare mirror content %q",snapshot.Content)}
}

func TestCheckAncestryDistinguishesAncestorAndNonAncestor(t *testing.T) {
	root, firstCommit, secondCommit, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil { t.Fatal(err) }

	status, err := client.CheckAncestry(context.Background(), testRepositoryID, firstCommit, secondCommit)
	if err != nil || status != AncestryAncestor {
		t.Fatalf("first -> second: status=%s err=%v, want ANCESTOR", status, err)
	}
	status, err = client.CheckAncestry(context.Background(), testRepositoryID, secondCommit, firstCommit)
	if err != nil || status != AncestryNotAncestor {
		t.Fatalf("second -> first: status=%s err=%v, want NOT_ANCESTOR", status, err)
	}
	status, err = client.CheckAncestry(context.Background(), testRepositoryID, firstCommit, firstCommit)
	if err != nil || status != AncestrySame {
		t.Fatalf("same commit: status=%s err=%v, want SAME_COMMIT", status, err)
	}
}

func TestCheckAncestryMissingCommitIsUnknown(t *testing.T) {
	root, firstCommit, _, _ := newTestMirror(t)
	client, err := NewClient(root, "git", 1024)
	if err != nil { t.Fatal(err) }
	missing := strings.Repeat("f", 40)
	status, err := client.CheckAncestry(context.Background(), testRepositoryID, missing, firstCommit)
	if err != nil || status != AncestryUnknown {
		t.Fatalf("missing commit: status=%s err=%v, want UNKNOWN", status, err)
	}
}

func TestDiffPathsReturnsBoundedChangedPaths(t *testing.T) {
	root, firstCommit, secondCommit, repoDir := newTestMirror(t)
	if err:=os.WriteFile(filepath.Join(repoDir,"new.go"),[]byte("package sample\n"),0o600);err!=nil{t.Fatal(err)}
	gitTestCommand(t,repoDir,"add","new.go")
	gitTestCommand(t,repoDir,"commit","-qm","add new file")
	thirdCommit:=gitTestCommand(t,repoDir,"rev-parse","HEAD")

	client,err:=NewClient(root,"git",1024);if err!=nil{t.Fatal(err)}
	paths,truncated,err:=client.DiffPaths(context.Background(),testRepositoryID,firstCommit,thirdCommit,10)
	if err!=nil{t.Fatal(err)}
	if truncated||len(paths)!=2{t.Fatalf("paths=%+v truncated=%v",paths,truncated)}
	if paths[0].ChangeType!="M"||paths[1].ChangeType!="A"{t.Fatalf("unexpected name-status output: %+v",paths)}
	_,_,err=client.DiffPaths(context.Background(),testRepositoryID,thirdCommit,firstCommit,10)
	if err!=ErrDiffNotDescendant{t.Fatalf("reverse diff error=%v, want ErrDiffNotDescendant",err)}
	if secondCommit==""{t.Fatal("test fixture second commit missing")}
}

func TestDiffPathsRejectsInvalidLimit(t *testing.T) {
	root,first,second,_:=newTestMirror(t)
	client,err:=NewClient(root,"git",1024);if err!=nil{t.Fatal(err)}
	if _,_,err:=client.DiffPaths(context.Background(),testRepositoryID,first,second,201);err==nil{
		t.Fatal("expected excessive diff limit to be rejected")
	}
}
