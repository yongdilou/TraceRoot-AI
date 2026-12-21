package gitreadonly

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/policy"
)

var (
	ErrInvalidReference = errors.New("invalid Git repository, commit or path")
	ErrBlobTooLarge = errors.New("Git blob exceeds configured size limit")
)

var (
	uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	commitPattern = regexp.MustCompile(`(?i)^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

type Client struct {
	root      string
	gitBinary string
	maxBlob   int64
}

type FileSnapshot struct {
	RepositoryID string `json:"repository_id"`
	CommitSHA    string `json:"commit_sha"`
	Path         string `json:"path"`
	BlobSHA      string `json:"blob_sha"`
	ContentSHA256 string `json:"content_sha256"`
	SizeBytes    int64 `json:"size_bytes"`
	Content      []byte `json:"-"`
}

func NewClient(mirrorRoot, gitBinary string, maxBlobBytes int64) (*Client, error) {
	if strings.TrimSpace(mirrorRoot) == "" {
		return nil, fmt.Errorf("Git mirror root is required")
	}
	absolute, err := filepath.Abs(mirrorRoot)
	if err != nil { return nil, err }
	realRoot, err := filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("resolve Git mirror root: %w", err) }
	info, err := os.Stat(realRoot)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("Git mirror root must be an existing directory")
	}
	if gitBinary == "" { gitBinary = "git" }
	if maxBlobBytes <= 0 { maxBlobBytes = 2 << 20 }
	resolvedBinary, err := exec.LookPath(gitBinary)
	if err != nil {
		return nil, fmt.Errorf("Git executable unavailable: %w", err)
	}
	return &Client{root: realRoot, gitBinary: resolvedBinary, maxBlob: maxBlobBytes}, nil
}

func (c *Client) ReadFile(ctx context.Context, repositoryID, commitSHA, filePath string) (FileSnapshot, error) {
	if c == nil || !uuidPattern.MatchString(repositoryID) || !commitPattern.MatchString(commitSHA) || !validRepoPath(filePath) {
		return FileSnapshot{}, ErrInvalidReference
	}
	repoDir, err := c.resolveRepository(repositoryID)
	if err != nil { return FileSnapshot{}, err }

	resolved, err := c.run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", strings.ToLower(commitSHA)+"^{commit}")
	if err != nil { return FileSnapshot{}, fmt.Errorf("resolve pinned Git commit: %w", err) }
	actualCommit := strings.TrimSpace(string(resolved))
	if !strings.EqualFold(actualCommit, commitSHA) {
		return FileSnapshot{}, ErrInvalidReference
	}

	blobOutput, err := c.run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", actualCommit+":"+filePath)
	if err != nil { return FileSnapshot{}, fmt.Errorf("resolve file at pinned commit: %w", err) }
	blobSHA := strings.TrimSpace(string(blobOutput))
	if !commitPattern.MatchString(blobSHA) {
		return FileSnapshot{}, ErrInvalidReference
	}
	objectType, err := c.run(ctx, repoDir, "cat-file", "-t", blobSHA)
	if err != nil || strings.TrimSpace(string(objectType)) != "blob" {
		return FileSnapshot{}, fmt.Errorf("%w: target is not a Git blob", ErrInvalidReference)
	}
	content, err := c.readBlob(ctx, repoDir, blobSHA)
	if err != nil { return FileSnapshot{}, err }
	sum := sha256.Sum256(content)
	return FileSnapshot{
		RepositoryID: repositoryID, CommitSHA: actualCommit, Path: filePath,
		BlobSHA: blobSHA, ContentSHA256: hex.EncodeToString(sum[:]),
		SizeBytes: int64(len(content)), Content: content,
	}, nil
}


type AncestryStatus = string

const (
	AncestrySame AncestryStatus = "SAME_COMMIT"
	AncestryAncestor AncestryStatus = "ANCESTOR"
	AncestryNotAncestor AncestryStatus = "NOT_ANCESTOR"
	AncestryUnknown AncestryStatus = "UNKNOWN"
)

// CheckAncestry verifies commit ancestry using only objects in the configured local mirror.
// Missing objects and shallow-history ambiguity are reported as UNKNOWN, never NOT_ANCESTOR.
func (c *Client) CheckAncestry(ctx context.Context, repositoryID, ancestorSHA, descendantSHA string) (AncestryStatus, error) {
	if c == nil || !uuidPattern.MatchString(repositoryID) ||
		!commitPattern.MatchString(ancestorSHA) || !commitPattern.MatchString(descendantSHA) {
		return AncestryUnknown, ErrInvalidReference
	}
	repoDir, err := c.resolveRepository(repositoryID)
	if err != nil {
		if ctx.Err() != nil { return AncestryUnknown, ctx.Err() }
		return AncestryUnknown, nil
	}

	resolve := func(sha string) (string, bool) {
		out, err := c.run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", strings.ToLower(sha)+"^{commit}")
		if err != nil { return "", false }
		actual := strings.TrimSpace(string(out))
		if !strings.EqualFold(actual, sha) { return "", false }
		return actual, true
	}
	ancestor, ok := resolve(ancestorSHA)
	if !ok { if ctx.Err() != nil { return AncestryUnknown, ctx.Err() }; return AncestryUnknown, nil }
	descendant, ok := resolve(descendantSHA)
	if !ok { if ctx.Err() != nil { return AncestryUnknown, ctx.Err() }; return AncestryUnknown, nil }
	if strings.EqualFold(ancestor, descendant) { return AncestrySame, nil }

	shallowOutput, err := c.run(ctx, repoDir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		if ctx.Err() != nil { return AncestryUnknown, ctx.Err() }
		return AncestryUnknown, nil
	}
	shallow := strings.TrimSpace(string(shallowOutput)) == "true"

	args := []string{"merge-base", "--is-ancestor", ancestor, descendant}
	if err := policy.ValidateGitArgs(args); err != nil { return AncestryUnknown, err }
	cmd := exec.CommandContext(ctx, c.gitBinary, append([]string{"-C", repoDir}, args...)...)
	cmd.Env = c.safeEnvironment()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err == nil { return AncestryAncestor, nil }
	if ctx.Err() != nil { return AncestryUnknown, ctx.Err() }
	if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
		if shallow { return AncestryUnknown, nil }
		return AncestryNotAncestor, nil
	}
	return AncestryUnknown, nil
}

func (c *Client) resolveRepository(repositoryID string) (string, error) {
	candidate := filepath.Join(c.root, repositoryID)
	realPath, err := filepath.EvalSymlinks(candidate)
	if err != nil { return "", fmt.Errorf("resolve repository mirror: %w", err) }
	relative, err := filepath.Rel(c.root, realPath)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrInvalidReference
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.IsDir() { return "", ErrInvalidReference }
	if !isGitRepository(realPath) {
		return "", fmt.Errorf("%w: mirror is not a Git repository", ErrInvalidReference)
	}
	return realPath, nil
}

func validRepoPath(value string) bool {
	if value == "" || strings.HasPrefix(value, "/") || strings.Contains(value, "\\") ||
		strings.ContainsRune(value, 0) || strings.ContainsAny(value, ":\n\r") {
		return false
	}
	clean := path.Clean(value)
	return clean == value && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func (c *Client) run(ctx context.Context, repoDir string, args ...string) ([]byte, error) {
	if err := policy.ValidateGitArgs(args); err != nil { return nil, err }
	argv := append([]string{"-C", repoDir}, args...)
	cmd := exec.CommandContext(ctx, c.gitBinary, argv...)
	cmd.Env = c.safeEnvironment()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if len(message) > 512 { message = message[:512] }
		if message == "" { return nil, err }
		return nil, fmt.Errorf("Git read command failed: %s", message)
	}
	return output, nil
}

func (c *Client) readBlob(ctx context.Context, repoDir, blobSHA string) ([]byte, error) {
	args := []string{"cat-file", "blob", blobSHA}
	if err := policy.ValidateGitArgs(args); err != nil { return nil, err }
	cmd := exec.CommandContext(ctx, c.gitBinary, append([]string{"-C", repoDir}, args...)...)
	cmd.Env = c.safeEnvironment()
	stdout, err := cmd.StdoutPipe()
	if err != nil { return nil, err }
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil { return nil, err }
	content, readErr := io.ReadAll(io.LimitReader(stdout, c.maxBlob+1))
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, readErr
	}
	if int64(len(content)) > c.maxBlob {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, ErrBlobTooLarge
	}
	if err := cmd.Wait(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if len(message) > 512 { message = message[:512] }
		return nil, fmt.Errorf("Git blob read failed: %s", message)
	}
	return content, nil
}

func (c *Client) safeEnvironment() []string {
	pathValue := os.Getenv("PATH")
	return []string{
		"PATH=" + pathValue,
		"HOME=/tmp",
		"LANG=C",
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_COUNT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_LFS_SKIP_SMUDGE=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_PROTOCOL_FROM_USER=0",
		"GIT_ALLOW_PROTOCOL=file",
	}
}

func isGitRepository(dir string) bool {
	gitDir := filepath.Join(dir, ".git")
	var objectsDir string
	if info, err := os.Lstat(gitDir); err == nil {
		// Do not follow .git symlinks or support gitfile worktrees: either can
		// redirect object reads outside the configured mirror root.
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return false
		}
		objectsDir = filepath.Join(gitDir, "objects")
	} else if !os.IsNotExist(err) {
		return false
	} else {
		// Also support bare mirrors; reject symlinks in control directories.
		head, headErr := os.Lstat(filepath.Join(dir, "HEAD"))
		objects, objectsErr := os.Lstat(filepath.Join(dir, "objects"))
		refs, refsErr := os.Lstat(filepath.Join(dir, "refs"))
		if headErr != nil || objectsErr != nil || refsErr != nil ||
			!head.Mode().IsRegular() || head.Mode()&os.ModeSymlink != 0 ||
			!objects.IsDir() || objects.Mode()&os.ModeSymlink != 0 ||
			!refs.IsDir() || refs.Mode()&os.ModeSymlink != 0 {
			return false
		}
		objectsDir = filepath.Join(dir, "objects")
	}
	// Alternates can make Git read object databases outside this mirror.
	alternates := filepath.Join(objectsDir, "info", "alternates")
	if _, err := os.Lstat(alternates); err == nil || !os.IsNotExist(err) {
		return false
	}
	return true
}
