package goldencase

import (
	"crypto/sha256"
	"debug"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

const (
	EvaluatorVersion = "traceroot.golden-case-evaluator.v1"

	// Bump this revision whenever evaluator behavior changes without a schema
	// or manifest change. It is part of the evaluator contract fingerprint.
	EvaluatorImplementationRevision = "1"

	EvaluatorContractSchemaVersion = "traceroot.golden-case-evaluator-contract.v1"
	EvaluationSchemaVersion = "traceroot.golden-case-evaluation.v1"
)

var fullRevisionPattern = regexp.MustCompile(`^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})package goldencase

import (
	"crypto/sha256"
	"debug"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

const (
	EvaluatorVersion = "traceroot.golden-case-evaluator.v1"

	// Bump this revision whenever evaluator behavior changes without a schema
	// or manifest change. It is part of the evaluator contract fingerprint.
	EvaluatorImplementationRevision = "1"

	EvaluatorContractSchemaVersion = "traceroot.golden-case-evaluator-contract.v1"
	EvaluationSchemaVersion = "traceroot.golden-case-evaluation.v1"
)

)

func IsFullRevision(value string) bool {
	return fullRevisionPattern.MatchString(strings.TrimSpace(value))
}

type EvaluatorContract struct {
	SHA256                    string          `json:"sha256"`
	EvaluatorVersion          string          `json:"evaluator_version"`
	ImplementationRevision    string          `json:"implementation_revision"`
	ManifestSchemaVersion     string          `json:"manifest_schema_version"`
	EvaluationSchemaVersion   string          `json:"evaluation_schema_version"`
	ManifestCatalogSHA256     string          `json:"manifest_catalog_sha256"`
	Descriptor                json.RawMessage `json:"descriptor"`
}

type EvaluatorIdentity struct {
	Contract       EvaluatorContract `json:"contract"`
	SourceRevision string            `json:"source_revision,omitempty"`
	SourceDirty    string            `json:"source_dirty"`
	GoVersion      string            `json:"go_version"`
	Platform       string            `json:"platform"`
}

type evaluatorContractMaterial struct {
	SchemaVersion             string `json:"schema_version"`
	EvaluatorVersion          string `json:"evaluator_version"`
	ImplementationRevision    string `json:"implementation_revision"`
	ManifestSchemaVersion     string `json:"manifest_schema_version"`
	EvaluationSchemaVersion   string `json:"evaluation_schema_version"`
	ManifestCatalogSHA256     string `json:"manifest_catalog_sha256"`
}

// EvaluatorIdentity returns a deterministic evaluator-contract fingerprint
// plus best-effort Go VCS build metadata. The contract digest pins the
// evaluator semantics revision and embedded manifest catalog; it is not a
// hash of the compiled executable and is not a signed build attestation.
func (c *Catalog) EvaluatorIdentity() (EvaluatorIdentity, error) {
	if c == nil || len(c.byID) == 0 {
		return EvaluatorIdentity{}, fmt.Errorf("golden-case catalog is empty")
	}

	manifests := make([]Manifest, 0, len(c.byID))
	for _, id := range c.IDs() {
		manifest, ok := c.Get(id)
		if !ok {
			return EvaluatorIdentity{}, fmt.Errorf("golden-case manifest %q disappeared from catalog", id)
		}
		manifests = append(manifests, manifest)
	}
	catalogBytes, err := json.Marshal(manifests)
	if err != nil {
		return EvaluatorIdentity{}, fmt.Errorf("encode embedded manifest catalog: %w", err)
	}
	catalogSum := sha256.Sum256(catalogBytes)
	catalogDigest := hex.EncodeToString(catalogSum[:])

	material := evaluatorContractMaterial{
		SchemaVersion:          EvaluatorContractSchemaVersion,
		EvaluatorVersion:       EvaluatorVersion,
		ImplementationRevision: EvaluatorImplementationRevision,
		ManifestSchemaVersion:  ManifestSchemaVersion,
		EvaluationSchemaVersion: EvaluationSchemaVersion,
		ManifestCatalogSHA256:  catalogDigest,
	}
	descriptor, err := json.Marshal(material)
	if err != nil {
		return EvaluatorIdentity{}, fmt.Errorf("encode evaluator contract: %w", err)
	}
	contractSum := sha256.Sum256(descriptor)

	identity := EvaluatorIdentity{
		Contract: EvaluatorContract{
			SHA256:                  hex.EncodeToString(contractSum[:]),
			EvaluatorVersion:        EvaluatorVersion,
			ImplementationRevision:  EvaluatorImplementationRevision,
			ManifestSchemaVersion:   ManifestSchemaVersion,
			EvaluationSchemaVersion: EvaluationSchemaVersion,
			ManifestCatalogSHA256:   catalogDigest,
			Descriptor:              descriptor,
		},
		SourceDirty: "UNKNOWN",
		GoVersion: runtime.Version(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
	}
	if buildInfo, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range buildInfo.Settings {
			switch setting.Key {
			case "vcs.revision":
				if fullRevisionPattern.MatchString(strings.TrimSpace(setting.Value)) {
					identity.SourceRevision = strings.ToLower(strings.TrimSpace(setting.Value))
				}
			case "vcs.modified":
				if setting.Value == "true" || setting.Value == "false" {
					identity.SourceDirty = setting.Value
				}
			}
		}
	}
	return identity, nil
}
