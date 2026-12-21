package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/repository"
)

type repositoryMemoryStore struct {
	items []repository.Repository
}
func (m *repositoryMemoryStore) Create(_ context.Context, input repository.CreateInput) (repository.Repository, error) {
	item := repository.Repository{
		ID: "e9428888-122b-4c91-b2c5-7e4f2e7f4c11",
		ProjectID: input.ProjectID,
		Name: input.Name,
		RemoteURL: input.RemoteURL,
		DefaultBranch: input.DefaultBranch,
		AccessMode: "READ_ONLY",
		CreatedAt: time.Now(),
	}
	m.items = append(m.items, item)
	return item, nil
}
func (m *repositoryMemoryStore) ListByProject(_ context.Context, projectID string, limit, offset int) ([]repository.Repository, error) {
	items := make([]repository.Repository, 0)
	for _, item := range m.items {
		if item.ProjectID == projectID {
			items = append(items, item)
		}
	}
	if offset >= len(items) {
		return items[:0], nil
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end], nil
}
func (m *repositoryMemoryStore) GetByID(_ context.Context, id string) (repository.Repository, error) {
	for _, item := range m.items {
		if item.ID == id {
			return item, nil
		}
	}
	return repository.Repository{}, repository.ErrNotFound
}

func TestRepositoryCreateAndListRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	store := &repositoryMemoryStore{}
	router := newTestRouter(Dependencies{RepositoryService: repository.NewService(store)})

	body := strings.NewReader(`{"name":"orders","remote_url":"https://github.com/acme/orders.git"}`)
	create := httptest.NewRecorder()
	router.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/repositories", body))
	if create.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", create.Code, create.Body.String())
	}
	var created repository.Repository
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.RemoteURL != "https://github.com/acme/orders" || created.AccessMode != "READ_ONLY" {
		t.Fatalf("unexpected repository response: %#v", created)
	}

	list := httptest.NewRecorder()
	router.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projectID+"/repositories", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d: %s", list.Code, list.Body.String())
	}
}

func TestRepositoryCreateRejectsUntrustedRemote(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projectID := "d9428888-122b-4c91-b2c5-7e4f2e7f4c11"
	router := newTestRouter(Dependencies{RepositoryService: repository.NewService(&repositoryMemoryStore{})})
	body := strings.NewReader(`{"name":"bad","remote_url":"http://127.0.0.1:9200/" }`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+projectID+"/repositories", body))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
