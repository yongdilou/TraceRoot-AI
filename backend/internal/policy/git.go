package policy

import (
	"fmt"
	"strings"
)

var allowedGitCommands = map[string]bool{
	"rev-parse": true, "show": true, "log": true, "diff": true,
	"blame": true, "status": true, "ls-tree": true, "cat-file": true, "merge-base": true,
}

// ValidateGitArgs validates argv before a future adapter invokes Git without a shell.
// Fetch/push/clone and repository scripts belong to separately controlled ingestion,
// not to the analysis tool exposed to an Agent.
func ValidateGitArgs(args []string) error {
	if len(args) == 0 || !allowedGitCommands[args[0]] {
		return fmt.Errorf("%w: git subcommand is not allowlisted", ErrForbidden)
	}
	for _, arg := range args[1:] {
		if strings.ContainsAny(arg, "\x00\n\r") ||
			strings.HasPrefix(arg, "--exec=") ||
			strings.HasPrefix(arg, "--upload-pack") ||
			strings.HasPrefix(arg, "--receive-pack") {
			return fmt.Errorf("%w: unsafe git argument", ErrForbidden)
		}
	}
	return nil
}
