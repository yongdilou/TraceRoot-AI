package repository

import (
	"errors"
	"testing"
)

const testProjectID = "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"

func TestCreateInputNormalizesAllowedRemote(t *testing.T) {
	input, err := (CreateInput{
		ProjectID: testProjectID,
		Name: "orders",
		RemoteURL: "https://github.com/acme/orders.git",
	}).NormalizeAndValidate()
	if err != nil {
		t.Fatal(err)
	}
	if input.RemoteURL != "https://github.com/acme/orders" {
		t.Fatalf("unexpected normalized remote: %q", input.RemoteURL)
	}
	if input.DefaultBranch != "main" {
		t.Fatalf("expected default branch main, got %q", input.DefaultBranch)
	}
}

func TestCreateInputRejectsUnsafeRemotes(t *testing.T) {
	cases := []string{
		"http://github.com/acme/orders",
		"https://user:pass@github.com/acme/orders",
		"https://github.com:8443/acme/orders",
		"https://github.com/acme/orders?token=secret",
		"https://github.com/acme/orders#readme",
		"https://127.0.0.1/acme/orders",
		"https://github.com/acme/../private",
		"https://github.com/acme/orders/extra",
		"file:///tmp/orders",
	}
	for _, remote := range cases {
		t.Run(remote, func(t *testing.T) {
			_, err := (CreateInput{ProjectID: testProjectID, Name: "orders", RemoteURL: remote}).NormalizeAndValidate()
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected ErrInvalid for %q, got %v", remote, err)
			}
		})
	}
}

func TestCreateInputAcceptsGitLabSubgroups(t *testing.T) {
	input, err := (CreateInput{
		ProjectID: testProjectID,
		Name: "frontend",
		RemoteURL: "https://gitlab.com/platform/apps/frontend.git",
		DefaultBranch: "release/2026.12",
	}).NormalizeAndValidate()
	if err != nil {
		t.Fatal(err)
	}
	if input.RemoteURL != "https://gitlab.com/platform/apps/frontend" {
		t.Fatalf("unexpected remote: %q", input.RemoteURL)
	}
}
