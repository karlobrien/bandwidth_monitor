package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockStore struct{}

func (m *mockStore) GetResults(limit, offset int) ([]Result, error) {
	return []Result{}, nil
}

func (m *mockStore) GetStats() (*Stats, error) {
	return &Stats{}, nil
}

func TestHealthEndpoint(t *testing.T) {
	srv := NewServer(&mockStore{}, nil, 8080)

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	srv.handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}
