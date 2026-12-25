package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
)

var ErrForbidden = errors.New("elasticsearch operation is not allowed by read-only policy")

type ESQueryPolicy struct {
	AllowedIndexPatterns []string
	MaxBodyBytes         int64
}

func (p ESQueryPolicy) ValidateRequest(method, requestPath string) error {
	if strings.Contains(requestPath, "://") || strings.Contains(requestPath, "\\") {
		return fmt.Errorf("%w: absolute URLs and backslashes are forbidden", ErrForbidden)
	}
	u, err := url.ParseRequestURI(requestPath)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%w: invalid path", ErrForbidden)
	}
	// Decode the path before applying policy so percent-encoded separators,
	// dot segments and operation names cannot bypass the allowlist.
	decodedPath, err := url.PathUnescape(u.EscapedPath())
	if err != nil || decodedPath == "" || strings.ContainsAny(decodedPath, "\\\x00\n\r") {
		return fmt.Errorf("%w: invalid escaped path", ErrForbidden)
	}
	if strings.Contains(decodedPath, "//") {
		return fmt.Errorf("%w: empty path segments are forbidden", ErrForbidden)
	}
	clean := path.Clean(decodedPath)
	if clean != decodedPath || strings.Contains(clean, "..") {
		return fmt.Errorf("%w: path traversal is forbidden", ErrForbidden)
	}
	parts := strings.Split(strings.Trim(clean, "/"), "/")
	if len(parts) != 2 || parts[0] == "" {
		return fmt.Errorf("%w: only index-scoped read endpoints are allowed", ErrForbidden)
	}
	index, operation := parts[0], parts[1]
	if !p.allowedIndex(index) {
		return fmt.Errorf("%w: index is not allowlisted", ErrForbidden)
	}

	switch strings.ToUpper(method) {
	case "GET", "POST":
		if operation == "_mapping" || operation == "_field_caps" {
			if strings.ToUpper(method) != "GET" {
				return fmt.Errorf("%w: only GET is allowed for %s", ErrForbidden, operation)
			}
		} else if operation != "_search" && operation != "_msearch" && operation != "_count" {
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
	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return fmt.Errorf("invalid query JSON: %w", err)
	}
	if containsForbiddenQueryFeature(value) {
		return fmt.Errorf("%w: scripts and runtime mappings are disabled", ErrForbidden)
	}
	return nil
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
			case "script", "script_score", "runtime_mappings", "script_fields":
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
