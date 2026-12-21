package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
)

var ErrInvalidDerivation = errors.New("invalid evidence derivation")

type Transformation struct {
	Kind        string    `json:"kind"`
	Version     string    `json:"version"`
	OccurredAt  time.Time `json:"occurred_at"`
	Description string    `json:"description,omitempty"`
}

type ParentEvidence struct {
	ID          string   `json:"id"`
	TaintLabels []string `json:"taint_labels,omitempty"`
}

type Provenance struct {
	SourceType        string           `json:"source_type"`
	SourceLocator     string           `json:"source_locator"`
	SourceVersion     string           `json:"source_version,omitempty"`
	CollectedAt       time.Time        `json:"collected_at"`
	Authority         string           `json:"authority,omitempty"`
	ParentEvidenceIDs []string         `json:"parent_evidence_ids,omitempty"`
	Transformations   []Transformation `json:"transformations,omitempty"`
	TaintLabels       []string         `json:"taint_labels,omitempty"`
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
			if normalized := strings.TrimSpace(label); normalized != "" {
				set[normalized] = struct{}{}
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

// BuildDerivedProvenance creates a provenance envelope for a derived artifact.
// It carries every parent label forward, preserves the explicit parent IDs, and
// adds a structural derived_artifact label. Approval is intentionally not an
// input: a reviewer decision cannot erase source taint.
func BuildDerivedProvenance(
	sourceLocator string,
	parents []ParentEvidence,
	transformation Transformation,
	additionalTaintLabels ...string,
) (Provenance, error) {
	sourceLocator = strings.TrimSpace(sourceLocator)
	for _, label := range additionalTaintLabels {
		if len(strings.TrimSpace(label)) > 128 {
			return Provenance{}, ErrInvalidDerivation
		}
	}
	transformation.Kind = strings.ToUpper(strings.TrimSpace(transformation.Kind))
	transformation.Version = strings.TrimSpace(transformation.Version)
	transformation.Description = strings.TrimSpace(transformation.Description)
	if sourceLocator == "" || len(sourceLocator) > 16384 ||
		len(parents) == 0 || len(parents) > 100 ||
		transformation.Kind == "" || len(transformation.Kind) > 64 ||
		transformation.Version == "" || len(transformation.Version) > 64 ||
		len(transformation.Description) > 2000 {
		return Provenance{}, ErrInvalidDerivation
	}
	if transformation.OccurredAt.IsZero() {
		transformation.OccurredAt = time.Now().UTC()
	} else {
		transformation.OccurredAt = transformation.OccurredAt.UTC()
	}

	parentIDs := make([]string, 0, len(parents))
	seen := make(map[string]struct{}, len(parents))
	labelSets := make([][]string, 0, len(parents)+2)
	labelSets = append(labelSets, []string{"derived_artifact"}, additionalTaintLabels)
	for _, parent := range parents {
		id := strings.TrimSpace(parent.ID)
		if id == "" {
			return Provenance{}, ErrInvalidDerivation
		}
		if _, exists := seen[id]; exists {
			return Provenance{}, ErrInvalidDerivation
		}
		seen[id] = struct{}{}
		parentIDs = append(parentIDs, id)
		labelSets = append(labelSets, parent.TaintLabels)
	}
	sort.Strings(parentIDs)

	return Provenance{
		SourceType:        "DERIVED",
		SourceLocator:     sourceLocator,
		CollectedAt:       transformation.OccurredAt,
		ParentEvidenceIDs: parentIDs,
		Transformations:   []Transformation{transformation},
		TaintLabels:       PropagateTaint(labelSets...),
	}, nil
}
