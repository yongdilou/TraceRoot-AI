package goldencase

import "testing"

func TestEvaluatorIdentityIsDeterministicAndIncludesManifestCatalog(t *testing.T) {
	catalog, err := LoadCatalog()
	if err != nil { t.Fatal(err) }
	first, err := catalog.EvaluatorIdentity()
	if err != nil { t.Fatal(err) }
	second, err := catalog.EvaluatorIdentity()
	if err != nil { t.Fatal(err) }

	if first.Contract.SHA256 == "" || len(first.Contract.SHA256) != 64 {
		t.Fatalf("expected a SHA-256 evaluator contract fingerprint, got %q", first.Contract.SHA256)
	}
	if first.Contract.SHA256 != second.Contract.SHA256 ||
		first.Contract.ManifestCatalogSHA256 != second.Contract.ManifestCatalogSHA256 ||
		string(first.Contract.Descriptor) != string(second.Contract.Descriptor) {
		t.Fatal("the same evaluator contract must produce stable descriptor and digest bytes")
	}
	if first.Contract.EvaluatorVersion != EvaluatorVersion ||
		first.Contract.ImplementationRevision != EvaluatorImplementationRevision ||
		first.Contract.ManifestSchemaVersion != ManifestSchemaVersion ||
		first.Contract.EvaluationSchemaVersion != EvaluationSchemaVersion {
		t.Fatalf("evaluator contract omitted a versioned component: %+v", first.Contract)
	}

	manifests := make([]Manifest, 0, len(catalog.IDs()))
	for _, id := range catalog.IDs() {
		manifest, ok := catalog.Get(id)
		if !ok { t.Fatalf("manifest %q missing", id) }
		manifests = append(manifests, manifest)
	}
	manifests[0].Description += " changed"
	changedCatalog, err := NewCatalogFromManifests(manifests...)
	if err != nil { t.Fatal(err) }
	changed, err := changedCatalog.EvaluatorIdentity()
	if err != nil { t.Fatal(err) }
	if changed.Contract.ManifestCatalogSHA256 == first.Contract.ManifestCatalogSHA256 ||
		changed.Contract.SHA256 == first.Contract.SHA256 {
		t.Fatal("changing an embedded manifest must change the evaluator contract fingerprint")
	}
}

func TestIsFullRevisionRequiresCompleteGitObjectID(t *testing.T) {
	for _, value := range []string{
		"0123456789012345678901234567890123456789",
		"012345678901234567890123456789012345678901234567890123456789abcd",
	} {
		if !IsFullRevision(value) { t.Fatalf("expected full revision to be accepted: %q", value) }
	}
	for _, value := range []string{"", "main", "abcdef", "0123456789-not-a-commit"} {
		if IsFullRevision(value) { t.Fatalf("expected non-full revision to be rejected: %q", value) }
	}
}
