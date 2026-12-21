package gitreadonly

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/policy"
)

var (
	ErrDiffNotDescendant = errors.New("candidate commit is not a descendant of the baseline")
	ErrDiffHistoryUnknown = errors.New("commit ancestry is unknown")
	ErrDiffTooLarge = errors.New("Git diff path list exceeds the configured limit")
)

type ChangedPath struct {
	Path string `json:"path"`
	ChangeType string `json:"change_type"`
}

const maxDiffOutputBytes = 2 << 20

// DiffPaths returns a bounded path-only diff between two full commit IDs.
// It refuses to diff diverged/unrelated or unverified histories. It never reads
// file contents, invokes textconv/external diff drivers, or modifies Git refs.
func (c *Client) DiffPaths(ctx context.Context, repositoryID, baselineSHA, candidateSHA string, limit int) ([]ChangedPath, bool, error) {
	if c == nil || !uuidPattern.MatchString(repositoryID) ||
		!commitPattern.MatchString(baselineSHA) || !commitPattern.MatchString(candidateSHA) ||
		limit < 1 || limit > 200 {
		return nil, false, ErrInvalidReference
	}

	ancestry, err := c.CheckAncestry(ctx, repositoryID, baselineSHA, candidateSHA)
	if err != nil { return nil, false, err }
	switch ancestry {
	case AncestrySame:
		return []ChangedPath{}, false, nil
	case AncestryAncestor:
	case AncestryNotAncestor:
		return nil, false, ErrDiffNotDescendant
	default:
		return nil, false, ErrDiffHistoryUnknown
	}

	repoDir, err := c.resolveRepository(repositoryID)
	if err != nil {
		if ctx.Err() != nil { return nil, false, ctx.Err() }
		return nil, false, ErrDiffHistoryUnknown
	}
	args := []string{"diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "--no-textconv",
		strings.ToLower(baselineSHA), strings.ToLower(candidateSHA), "--"}
	if err := policy.ValidateGitArgs(args); err != nil { return nil, false, err }
	cmd := exec.CommandContext(ctx, c.gitBinary, append([]string{"-C", repoDir}, args...)...)
	cmd.Env = c.safeEnvironment()
	stdout, err := cmd.StdoutPipe()
	if err != nil { return nil, false, err }
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil { return nil, false, err }
	raw, readErr := io.ReadAll(io.LimitReader(stdout, maxDiffOutputBytes+1))
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, false, readErr
	}
	if len(raw) > maxDiffOutputBytes {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, false, ErrDiffTooLarge
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil { return nil, false, ctx.Err() }
		message := strings.TrimSpace(stderr.String())
		if len(message) > 512 { message = message[:512] }
		return nil, false, errors.New("Git path diff failed: "+message)
	}

	tokens := strings.Split(string(raw), "\x00")
	if len(tokens) > 0 && tokens[len(tokens)-1] == "" { tokens = tokens[:len(tokens)-1] }
	items := make([]ChangedPath, 0, limit)
	for i := 0; i < len(tokens); {
		if i+1 >= len(tokens) { return nil, false, errors.New("Git returned a malformed name-status diff") }
		status, filePath := tokens[i], tokens[i+1]
		i += 2
		if len(status) == 0 || len(status) > 2 || !validRepoPath(filePath) {
			return nil, false, ErrInvalidReference
		}
		if len(items) < limit {
			items = append(items, ChangedPath{Path:filePath, ChangeType:status})
		}
	}
	truncated := len(tokens)/2 > limit
	if items == nil { items = []ChangedPath{} }
	return items, truncated, nil
}
