package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

type Transformation struct {
	Kind        string    `json:"kind"`
	Version     string    `json:"version"`
	OccurredAt  time.Time `json:"occurred_at"`
	Description string    `json:"description,omitempty"`
}

type Provenance struct {
	SourceType      string           `json:"source_type"`
	SourceLocator   string           `json:"source_locator"`
	SourceVersion   string           `json:"source_version,omitempty"`
	CollectedAt     time.Time        `json:"collected_at"`
	Authority       string           `json:"authority,omitempty"`
	Transformations []Transformation `json:"transformations,omitempty"`
	TaintLabels     []string         `json:"taint_labels,omitempty"`
}

// HashContent creates a stable SHA-256 anchor for a captured evidence payload.
func HashContent(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// PropagateTaint unions parent taint labels. A summarization or approval
// operation must not silently clear source contamination.
func PropagateTaint(parents ...[]string) []string {
	set := make(map[string]struct{})
	for _, labels := range parents {
		for _, label := range labels {
			if label != "" {
				set[label] = struct{}{}
			}
		}
	}
	result := make([]string, 0, len(set))
	for label := range set {
		result = append(result, label)
	}
	sort.Strings(result)
	return result
}
