package gitreadonly

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/policy"
)

var (
	ErrTreeTooLarge = errors.New("Git tree listing exceeds configured size limit")
	ErrTooManyFiles = errors.New("Git tree contains more files than the configured limit")
)

type TreeSnapshot struct {
	RepositoryID string
	CommitSHA    string
	TreeSHA      string
	Paths        []string
	Truncated    bool
}

// ListFiles lists paths from one immutable commit. The output is bounded before
// it is parsed so a large repository cannot create unbounded memory pressure.
func (c *Client) ListFiles(ctx context.Context, repositoryID, commitSHA string, maxEntries int) (TreeSnapshot, error) {
	if c == nil || !uuidPattern.MatchString(repositoryID) || !commitPattern.MatchString(commitSHA) {
		return TreeSnapshot{}, ErrInvalidReference
	}
	if maxEntries < 1 {
		maxEntries = 100
	}
	if maxEntries > 1000 {
		maxEntries = 1000
	}
	repoDir, err := c.resolveRepository(repositoryID)
	if err != nil {
		return TreeSnapshot{}, err
	}
	resolved, err := c.run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", strings.ToLower(commitSHA)+"^{commit}")
	if err != nil {
		return TreeSnapshot{}, fmt.Errorf("resolve pinned Git commit: %w", err)
	}
	actualCommit := strings.TrimSpace(string(resolved))
	if !strings.EqualFold(actualCommit, commitSHA) {
		return TreeSnapshot{}, ErrInvalidReference
	}
	treeOutput, err := c.run(ctx, repoDir, "rev-parse", "--verify", "--end-of-options", actualCommit+"^{tree}")
	if err != nil {
		return TreeSnapshot{}, fmt.Errorf("resolve pinned Git tree: %w", err)
	}
	treeSHA := strings.TrimSpace(string(treeOutput))
	if !commitPattern.MatchString(treeSHA) {
		return TreeSnapshot{}, ErrInvalidReference
	}

	args := []string{"ls-tree", "-r", "--name-only", "-z", actualCommit}
	if err := policy.ValidateGitArgs(args); err != nil {
		return TreeSnapshot{}, err
	}
	cmd := exec.CommandContext(ctx, c.gitBinary, append([]string{"-C", repoDir}, args...)...)
	cmd.Env = c.safeEnvironment()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return TreeSnapshot{}, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return TreeSnapshot{}, err
	}
	const maxTreeBytes = 8 << 20
	raw, readErr := io.ReadAll(io.LimitReader(stdout, maxTreeBytes+1))
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return TreeSnapshot{}, readErr
	}
	if len(raw) > maxTreeBytes {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return TreeSnapshot{}, ErrTreeTooLarge
	}
	if err := cmd.Wait(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if len(message) > 512 {
			message = message[:512]
		}
		return TreeSnapshot{}, fmt.Errorf("Git tree listing failed: %s", message)
	}

	result := TreeSnapshot{
		RepositoryID: repositoryID,
		CommitSHA: actualCommit,
		TreeSHA: treeSHA,
		Paths: make([]string, 0, maxEntries),
	}
	for _, rawPath := range strings.Split(string(raw), "\x00") {
		if rawPath == "" {
			continue
		}
		if !validRepoPath(rawPath) {
			return TreeSnapshot{}, ErrInvalidReference
		}
		if len(result.Paths) >= maxEntries {
			result.Truncated = true
			break
		}
		result.Paths = append(result.Paths, rawPath)
	}
	return result, nil
}
