package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	router := NewRouter()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	// Verify HTTP status code.
	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusOK,
			recorder.Code,
		)
	}

	// Verify Content-Type header.
	contentType := recorder.Header().Get("Content-Type")

	if contentType != "application/json" {
		t.Errorf(
			"expected Content-Type application/json, got %s",
			contentType,
		)
	}

	// Verify response body.
	expected := `{"status":"ok"}`

	if recorder.Body.String() != expected {
		t.Errorf(
			"expected response %s, got %s",
			expected,
			recorder.Body.String(),
		)
	}
}
