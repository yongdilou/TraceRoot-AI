package project

import (
	"context"
	"testing"
)

type memoryRepository struct {
	created Project
}

func (m *memoryRepository) Create(_ context.Context, input CreateInput) (Project, error) {
	m.created = Project{Key: input.Key, Name: input.Name, Description: input.Description, Status: "ACTIVE"}
	return m.created, nil
}
func (m *memoryRepository) List(context.Context, int, int) ([]Project, error) {
	return []Project{m.created}, nil
}
func (m *memoryRepository) GetByID(context.Context, string) (Project, error) {
	return m.created, nil
}

func TestCreateNormalizesInput(t *testing.T) {
	repo := &memoryRepository{}
	svc := NewService(repo)
	got, err := svc.Create(context.Background(), CreateInput{Key: " My_Project ", Name: " Demo ", CreatedBySubject: "test-creator"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Key != "my_project" || got.Name != "Demo" {
		t.Fatalf("unexpected normalized project: %#v", got)
	}
}

func TestCreateRejectsInvalidKey(t *testing.T) {
	svc := NewService(&memoryRepository{})
	if _, err := svc.Create(context.Background(), CreateInput{Key: "../prod", Name: "Bad"}); err == nil {
		t.Fatal("expected invalid project key to be rejected")
	}
}

func TestPaginationBounds(t *testing.T) {
	svc := NewService(&memoryRepository{})
	if _, err := svc.List(context.Background(), 101, 0); err == nil {
		t.Fatal("expected oversized page to be rejected")
	}
	if _, err := svc.List(context.Background(), 10, -1); err == nil {
		t.Fatal("expected negative offset to be rejected")
	}
}
