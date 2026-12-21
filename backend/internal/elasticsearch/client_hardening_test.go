package elasticsearch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSearchDoesNotFollowRedirects(t *testing.T) {
	var destinationHit atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destinationHit.Store(true)
		_, _ = w.Write([]byte("{\"hits\":{\"total\":{\"value\":0},\"hits\":[]}}"))
	}))
	defer destination.Close()

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	defer redirect.Close()

	client, err := NewClient(Config{
		BaseURL: redirect.URL,
		AllowedIndexPatterns: []string{"app-logs-*"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Search(context.Background(), "app-logs-prod", []byte("{\"query\":{\"match_all\":{}}}"))
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("expected redirect response to be rejected, got %v", err)
	}
	if destinationHit.Load() {
		t.Fatal("HTTP client followed an Elasticsearch redirect")
	}
}

func TestSearchRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(strings.Repeat("x", 256)))
	}))
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
		AllowedIndexPatterns: []string{"app-logs-*"},
		MaxResponseBytes: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Search(context.Background(), "app-logs-prod", []byte("{\"query\":{\"match_all\":{}}}"))
	if !errors.Is(err, ErrResponseLarge) {
		t.Fatalf("expected ErrResponseLarge, got %v", err)
	}
}
