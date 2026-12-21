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

	"github.com/yongdilou/TraceRoot-AI/backend/internal/project"
)

type projectMemoryStore struct {
	items []project.Project
}

func (m *projectMemoryStore) Create(_ context.Context, input project.CreateInput) (project.Project, error) {
	item := project.Project{
		ID: "d9428888-122b-4c91-b2c5-7e4f2e7f4c11", Key: input.Key,
		Name: input.Name, Description: input.Description, Status: "ACTIVE",
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	m.items = append(m.items, item)
	return item, nil
}
func (m *projectMemoryStore) List(_ context.Context, limit, offset int) ([]project.Project, error) {
	if offset >= len(m.items) {
		return []project.Project{}, nil
	}
	end := offset + limit
	if end > len(m.items) {
		end = len(m.items)
	}
	return m.items[offset:end], nil
}
func (m *projectMemoryStore) GetByID(_ context.Context, id string) (project.Project, error) {
	for _, item := range m.items {
		if item.ID == id {
			return item, nil
		}
	}
	return project.Project{}, project.ErrNotFound
}

func TestProjectCreateAndListRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &projectMemoryStore{}
	service := project.NewService(store)
	router := newTestRouter(Dependencies{ProjectService: service})

	body := strings.NewReader(`{"key":"trace_demo","name":"Trace Demo","description":"test project"}`)
	create := httptest.NewRecorder()
	router.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/api/v1/projects", body))
	if create.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", create.Code, create.Body.String())
	}

	list := httptest.NewRecorder()
	router.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/v1/projects?limit=10&offset=0", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", list.Code)
	}
	var payload struct {
		Items []project.Project `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Key != "trace_demo" {
		t.Fatalf("unexpected list payload: %#v", payload.Items)
	}
}

func TestProjectCreateRejectsInvalidKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newTestRouter(Dependencies{ProjectService: project.NewService(&projectMemoryStore{})})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(`{"key":"../prod","name":"Bad"}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
