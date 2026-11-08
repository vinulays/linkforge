package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vinulays/linkforge/internal/link"
)

type fakeLinkService struct {
	create  func(context.Context, string, *time.Time) (link.Link, error)
	resolve func(context.Context, string) (link.Link, error)
}

func (f fakeLinkService) Create(
	ctx context.Context,
	url string,
	expiresAt *time.Time,
) (link.Link, error) {
	return f.create(ctx, url, expiresAt)
}

func (f fakeLinkService) Resolve(
	ctx context.Context,
	code string,
) (link.Link, error) {
	return f.resolve(ctx, code)
}

func newTestRouter(service LinkService) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return NewRouter(service, "http://localhost:8080", logger)
}

func TestHealthEndpoint(t *testing.T) {
	router := newTestRouter(fakeLinkService{})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("unexpected Content-Type: %s", got)
	}

	if got := recorder.Body.String(); got != `{"status":"ok"}` {
		t.Errorf("unexpected body: %s", got)
	}
}

func TestCreateLink(t *testing.T) {
	now := time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)

	service := fakeLinkService{
		create: func(
			_ context.Context,
			destination string,
			_ *time.Time,
		) (link.Link, error) {
			if destination != "https://example.com" {
				t.Errorf("unexpected destination: %s", destination)
			}

			return link.Link{
				ShortCode:   "aB72xQ9z",
				OriginalURL: destination,
				Status:      link.StatusActive,
				CreatedAt:   now,
			}, nil
		},
	}

	router := newTestRouter(service)

	body := []byte(`{"url":"https://example.com"}`)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/links",
		bytes.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	var response createLinkResponse

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	if response.ShortCode != "aB72xQ9z" {
		t.Errorf("unexpected short code: %s", response.ShortCode)
	}

	if response.ShortURL != "http://localhost:8080/aB72xQ9z" {
		t.Errorf("unexpected short URL: %s", response.ShortURL)
	}

	if got := recorder.Header().Get("Location"); got != response.ShortURL {
		t.Errorf("unexpected Location: %s", got)
	}
}

func TestCreateLinkInvalidJSON(t *testing.T) {
	router := newTestRouter(fakeLinkService{})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/links",
		bytes.NewBufferString(`{"url":`),
	)
	req.Header.Set("Content-Type", "application/json")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", recorder.Code)
	}
}

func TestRedirect(t *testing.T) {
	service := fakeLinkService{
		resolve: func(
			_ context.Context,
			code string,
		) (link.Link, error) {
			if code != "aB72xQ9z" {
				t.Errorf("unexpected code: %s", code)
			}

			return link.Link{
				ShortCode:   code,
				OriginalURL: "https://example.com",
				Status:      link.StatusActive,
			}, nil
		},
	}

	router := newTestRouter(service)

	req := httptest.NewRequest(http.MethodGet, "/aB72xQ9z", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusFound {
		t.Fatalf("expected 302, got %d", recorder.Code)
	}

	if got := recorder.Header().Get("Location"); got != "https://example.com" {
		t.Errorf("unexpected redirect location: %s", got)
	}

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("unexpected Cache-Control: %s", got)
	}
}

func TestRedirectNotFound(t *testing.T) {
	service := fakeLinkService{
		resolve: func(
			_ context.Context,
			_ string,
		) (link.Link, error) {
			return link.Link{}, link.ErrNotFound
		},
	}

	router := newTestRouter(service)

	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", recorder.Code)
	}
}

func TestRedirectDatabaseError(t *testing.T) {
	service := fakeLinkService{
		resolve: func(
			_ context.Context,
			_ string,
		) (link.Link, error) {
			return link.Link{}, errors.New("database unavailable")
		},
	}

	router := newTestRouter(service)

	req := httptest.NewRequest(http.MethodGet, "/aB72xQ9z", nil)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", recorder.Code)
	}
}
