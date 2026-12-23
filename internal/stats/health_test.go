package stats

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	handler := NewHealthHandler(router)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if w.Body.String() != "ok\n" {
		t.Errorf("expected 'ok\\n', got %q", w.Body.String())
	}
}

func TestHealthEndpointMethodNotAllowed(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	handler := NewHealthHandler(router)

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	handler := NewMetricsHandler(router)

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	body := w.Body.String()
	expected := []string{
		"zombie_stats_messages_received_total",
		"zombie_stats_messages_dropped_total",
		"zombie_stats_parquet_files_written_total",
		"zombie_stats_parquet_bytes_written_total",
		"zombie_stats_namespaces_active",
	}
	for _, metric := range expected {
		if !containsSubstring(body, metric) {
			t.Errorf("missing metric: %s", metric)
		}
	}

	ct := w.Header().Get("Content-Type")
	if ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Errorf("unexpected content type: %s", ct)
	}
}

func TestMetricsEndpointMethodNotAllowed(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	handler := NewMetricsHandler(router)

	req := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", w.Code)
	}
}

func TestMetricsReflectsActivity(t *testing.T) {
	tmpDir := t.TempDir()
	router := NewRouter([]byte(tmpDir))
	defer router.Close()

	// Record some activity.
	router.RecordDropped()

	handler := NewMetricsHandler(router)
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	body := w.Body.String()
	if !containsSubstring(body, "zombie_stats_messages_dropped_total 1") {
		t.Errorf("expected dropped=1 in metrics, got: %s", body)
	}
}

func containsSubstring(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstring(s, sub)
}

func searchSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
