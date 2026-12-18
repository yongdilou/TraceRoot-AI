package repository

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalid          = errors.New("invalid repository input")
	ErrConflict         = errors.New("repository already exists")
	ErrNotFound         = errors.New("repository not found")
	ErrProjectNotFound  = errors.New("project not found")
)

var (
	repositoryNamePattern = regexp.MustCompile(`^[[:print:]]+$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
	pathSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

type Repository struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	Name          string    `json:"name"`
	RemoteURL     string    `json:"remote_url"`
	DefaultBranch string    `json:"default_branch"`
	AccessMode    string    `json:"access_mode"`
	CreatedAt     time.Time `json:"created_at"`
}

type CreateInput struct {
	ProjectID     string
	Name          string
	RemoteURL     string
	DefaultBranch string
}

func (in CreateInput) NormalizeAndValidate() (CreateInput, error) {
	in.ProjectID = strings.TrimSpace(in.ProjectID)
	in.Name = strings.TrimSpace(in.Name)
	in.RemoteURL = strings.TrimSpace(in.RemoteURL)
	in.DefaultBranch = strings.TrimSpace(in.DefaultBranch)

	if !isUUID(in.ProjectID) {
		return in, fmt.Errorf("%w: project_id must be a UUID", ErrInvalid)
	}
	if in.Name == "" || len(in.Name) > 100 || !repositoryNamePattern.MatchString(in.Name) {
		return in, fmt.Errorf("%w: name is required and must be at most 100 characters", ErrInvalid)
	}
	normalizedURL, err := normalizeRemoteURL(in.RemoteURL)
	if err != nil {
		return in, fmt.Errorf("%w: remote_url must be an HTTPS GitHub or GitLab repository URL without credentials, query or fragment", ErrInvalid)
	}
	in.RemoteURL = normalizedURL
	if in.DefaultBranch == "" {
		in.DefaultBranch = "main"
	}
	if !branchPattern.MatchString(in.DefaultBranch) ||
		strings.Contains(in.DefaultBranch, "..") ||
		strings.Contains(in.DefaultBranch, "//") ||
		strings.HasSuffix(in.DefaultBranch, "/") ||
		strings.Contains(in.DefaultBranch, "@{") {
		return in, fmt.Errorf("%w: default_branch is not a valid branch name", ErrInvalid)
	}
	return in, nil
}

func normalizeRemoteURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return "", ErrInvalid
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" || (host != "github.com" && host != "gitlab.com") ||
		u.User != nil || u.Port() != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.Opaque != "" || u.RawPath != "" || u.Host != host {
		return "", ErrInvalid
	}
	if strings.Contains(u.Path, "%") || strings.Contains(u.Path, "//") {
		return "", ErrInvalid
	}
	trimmed := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/")
	if trimmed == "" || strings.HasPrefix(u.Path, "//") {
		return "", ErrInvalid
	}
	parts := strings.Split(trimmed, "/")
	if host == "github.com" && len(parts) != 2 {
		return "", ErrInvalid
	}
	if len(parts) < 2 {
		return "", ErrInvalid
	}
	for i, part := range parts {
		if part == "" || part == "." || part == ".." || !pathSegmentPattern.MatchString(part) {
			return "", ErrInvalid
		}
		if i == len(parts)-1 {
			parts[i] = strings.TrimSuffix(part, ".git")
			if parts[i] == "" {
				return "", ErrInvalid
			}
		}
	}
	return "https://" + host + "/" + strings.Join(parts, "/"), nil
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, r := range value {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
				return false
			}
		}
	}
	return true
}
