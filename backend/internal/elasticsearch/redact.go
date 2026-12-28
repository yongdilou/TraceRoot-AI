package elasticsearch

import "strings"

// RedactSource creates a detached, recursively redacted copy of an ES _source map.
// Runtime logs are untrusted data and may contain credentials or personal information.
func RedactSource(source map[string]any) map[string]any {
	if source == nil {
		return map[string]any{}
	}
	value := redactValue(source)
	result, ok := value.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return result
}

func redactValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, child := range v {
			if isSensitiveField(key) {
				out[key] = "[REDACTED]"
			} else {
				out[key] = redactValue(child)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = redactValue(child)
		}
		return out
	default:
		return value
	}
}

func isSensitiveField(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "").Replace(key))
	for _, marker := range []string{
		"password", "passwd", "secret", "authorization", "cookie", "token",
		"apikey", "accesskey", "privatekey", "email", "phone", "mobile",
		"identitynumber", "idcard", "creditcard", "bankaccount",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}
