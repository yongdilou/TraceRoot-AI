package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var ErrForbidden = errors.New("elasticsearch operation is not allowed by read-only policy")

var concreteIndexPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,254}$")

const (
	maxSearchPageSize = int64(100)
	maxSearchWindow   = int64(1000)
)

type ESQueryPolicy struct {
	AllowedIndexPatterns []string
	MaxBodyBytes         int64
}

func (p ESQueryPolicy) ValidateRequest(method, requestPath string) error {
	if strings.Contains(requestPath, "://") || strings.Contains(requestPath, "\\") || strings.Contains(requestPath, "%") {
		return fmt.Errorf("%w: absolute URLs, encoded paths and backslashes are forbidden", ErrForbidden)
	}
	u, err := url.ParseRequestURI(requestPath)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%w: invalid path", ErrForbidden)
	}
	clean := path.Clean(u.Path)
	if clean != u.Path || strings.Contains(clean, "..") {
		return fmt.Errorf("%w: path traversal is forbidden", ErrForbidden)
	}
	parts := strings.Split(strings.Trim(clean, "/"), "/")
	if len(parts) != 2 || parts[0] == "" {
		return fmt.Errorf("%w: only index-scoped read endpoints are allowed", ErrForbidden)
	}
	index, operation := parts[0], parts[1]
	if !concreteIndexPattern.MatchString(index) || index == "." || index == ".." {
		return fmt.Errorf("%w: a single concrete lowercase index name is required", ErrForbidden)
	}
	if !p.allowedIndex(index) {
		return fmt.Errorf("%w: index is not allowlisted", ErrForbidden)
	}

	switch strings.ToUpper(method) {
	case "GET", "POST":
		if operation == "_mapping" || operation == "_field_caps" {
			if strings.ToUpper(method) != "GET" {
				return fmt.Errorf("%w: only GET is allowed for %s", ErrForbidden, operation)
			}
		} else if operation != "_search" && operation != "_count" {
			// _msearch is intentionally excluded: this client exposes one bounded
			// JSON query per request and does not need the more complex NDJSON API.
			return fmt.Errorf("%w: endpoint %s is not allowlisted", ErrForbidden, operation)
		}
	default:
		return fmt.Errorf("%w: method is not allowlisted", ErrForbidden)
	}
	return nil
}

func (p ESQueryPolicy) ValidateSearchBody(body []byte) error {
	limit := p.MaxBodyBytes
	if limit <= 0 {
		limit = 1 << 20
	}
	if int64(len(body)) > limit {
		return fmt.Errorf("%w: query body exceeds %d bytes", ErrForbidden, limit)
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return fmt.Errorf("invalid query JSON: %w", err)
	}
	if root == nil {
		return fmt.Errorf("%w: query body must be a JSON object", ErrForbidden)
	}

	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return fmt.Errorf("invalid query JSON: %w", err)
	}
	if containsForbiddenQueryFeature(value) {
		return fmt.Errorf("%w: scripts, opaque DSL and unbounded search contexts are disabled", ErrForbidden)
	}

	size, err := searchInteger(root, "size", 10)
	if err != nil {
		return err
	}
	from, err := searchInteger(root, "from", 0)
	if err != nil {
		return err
	}
	if size < 0 || size > maxSearchPageSize {
		return fmt.Errorf("%w: size must be between 0 and %d", ErrForbidden, maxSearchPageSize)
	}
	if from < 0 || from > maxSearchWindow || from+size > maxSearchWindow {
		return fmt.Errorf("%w: from + size must stay within the %d-result window", ErrForbidden, maxSearchWindow)
	}
	return nil
}

func searchInteger(root map[string]json.RawMessage, key string, fallback int64) (int64, error) {
	raw, ok := root[key]
	if !ok {
		return fallback, nil
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s must be an integer", ErrForbidden, key)
	}
	return value, nil
}

func (p ESQueryPolicy) allowedIndex(index string) bool {
	for _, pattern := range p.AllowedIndexPatterns {
		if matched, _ := path.Match(pattern, index); matched {
			return true
		}
	}
	return false
}

func containsForbiddenQueryFeature(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			switch strings.ToLower(key) {
			case "script", "script_score", "runtime_mappings", "script_fields",
				"wrapper", "scroll", "search_after", "pit":
				return true
			}
			if containsForbiddenQueryFeature(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if containsForbiddenQueryFeature(child) {
				return true
			}
		}
	}
	return false
}
