package goldencase

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
)

//go:embed testdata/*.json
var manifestFiles embed.FS

var (
	manifestIDPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,79}$`)
	evidenceTypePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
	checkIDPattern      = regexp.MustCompile(`^[a-z][a-z0-9_]{1,79}$`)
)

type Catalog struct {
	byID map[string]Manifest
}

func LoadCatalog() (*Catalog, error) {
	entries, err := fs.ReadDir(manifestFiles, "testdata")
	if err != nil {
		return nil, fmt.Errorf("read embedded golden-case manifests: %w", err)
	}
	catalog := &Catalog{byID: make(map[string]Manifest, len(entries))}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, readErr := manifestFiles.ReadFile("testdata/" + entry.Name())
		if readErr != nil {
			return nil, fmt.Errorf("read manifest %s: %w", entry.Name(), readErr)
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		var manifest Manifest
		if decodeErr := decoder.Decode(&manifest); decodeErr != nil {
			return nil, fmt.Errorf("decode manifest %s: %w", entry.Name(), decodeErr)
		}
		if decodeErr := decoder.Decode(new(any)); decodeErr != io.EOF {
			return nil, fmt.Errorf("manifest %s contains trailing JSON data", entry.Name())
		}
		if err := validateManifest(manifest); err != nil {
			return nil, fmt.Errorf("manifest %s: %w", entry.Name(), err)
		}
		if _, exists := catalog.byID[manifest.ID]; exists {
			return nil, fmt.Errorf("duplicate golden-case ID %q", manifest.ID)
		}
		catalog.byID[manifest.ID] = manifest
	}
	if len(catalog.byID) == 0 {
		return nil, fmt.Errorf("golden-case catalog is empty")
	}
	return catalog, nil
}

// NewCatalogFromManifests constructs an isolated catalog from immutable manifest
// material captured in a verified evaluation snapshot. It deliberately does not
// substitute the latest embedded manifest for a historical version.
func NewCatalogFromManifests(manifests ...Manifest) (*Catalog, error) {
	if len(manifests) == 0 {
		return nil, fmt.Errorf("at least one golden-case manifest is required")
	}
	catalog := &Catalog{byID: make(map[string]Manifest, len(manifests))}
	for _, manifest := range manifests {
		if err := validateManifest(manifest); err != nil {
			return nil, fmt.Errorf("validate golden-case manifest %q: %w", manifest.ID, err)
		}
		if _, exists := catalog.byID[manifest.ID]; exists {
			return nil, fmt.Errorf("duplicate golden-case ID %q", manifest.ID)
		}
		manifest.RequiredChecks = append([]CheckRequirement(nil), manifest.RequiredChecks...)
		manifest.RequiredEvidence = append([]EvidenceRequirement(nil), manifest.RequiredEvidence...)
		catalog.byID[manifest.ID] = manifest
	}
	return catalog, nil
}

func (c *Catalog) Get(caseID string) (Manifest, bool) {
	if c == nil {
		return Manifest{}, false
	}
	manifest, ok := c.byID[caseID]
	return manifest, ok
}

func (c *Catalog) IDs() []string {
	if c == nil {
		return nil
	}
	ids := make([]string, 0, len(c.byID))
	for id := range c.byID {
		ids = append(ids, id)
	}
	sortStrings(ids)
	return ids
}

func validateManifest(m Manifest) error {
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("schema_version must be %q", ManifestSchemaVersion)
	}
	if !manifestIDPattern.MatchString(m.ID) || strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Description) == "" {
		return fmt.Errorf("id, title and description are required")
	}
	if m.MinimumAlternatives < 0 || m.MinimumAlternatives > 20 {
		return fmt.Errorf("minimum_alternatives must be between 0 and 20")
	}
	if len(m.RequiredChecks) == 0 {
		return fmt.Errorf("at least one required check is required")
	}
	seenChecks := make(map[string]struct{}, len(m.RequiredChecks))
	for _, check := range m.RequiredChecks {
		if !checkIDPattern.MatchString(check.ID) || strings.TrimSpace(check.Description) == "" {
			return fmt.Errorf("each required check needs a valid ID and description")
		}
		if _, exists := seenChecks[check.ID]; exists {
			return fmt.Errorf("duplicate required check %q", check.ID)
		}
		seenChecks[check.ID] = struct{}{}
	}
	seenEvidence := make(map[string]struct{}, len(m.RequiredEvidence))
	for _, requirement := range m.RequiredEvidence {
		if !evidenceTypePattern.MatchString(requirement.Type) || requirement.MinimumCount < 1 || requirement.MinimumCount > 100 {
			return fmt.Errorf("invalid required evidence definition for %q", requirement.Type)
		}
		if _, exists := seenEvidence[requirement.Type]; exists {
			return fmt.Errorf("duplicate required evidence type %q", requirement.Type)
		}
		seenEvidence[requirement.Type] = struct{}{}
	}
	return nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
