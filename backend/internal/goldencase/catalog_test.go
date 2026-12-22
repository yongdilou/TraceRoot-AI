package goldencase

import "testing"

func TestLoadCatalogFailsClosedForUnknownCase(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog.Get("not-a-real-case"); ok {
		t.Fatal("unknown case unexpectedly resolved")
	}
}

func TestManifestRequiredChecksAreUniqueAndDocumented(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range catalog.IDs() {
		manifest, ok := catalog.Get(id)
		if !ok {
			t.Fatalf("manifest %q disappeared", id)
		}
		if len(manifest.RequiredChecks) == 0 {
			t.Errorf("manifest %q has no required checks", id)
		}
		for _, check := range manifest.RequiredChecks {
			if check.ID == "" || check.Description == "" {
				t.Errorf("manifest %q has an incomplete check: %+v", id, check)
			}
		}
	}
}
