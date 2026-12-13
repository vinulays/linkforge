package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vinulays/linkforge/internal/link"
)

func TestCreateLinkAliasInput(t *testing.T) {
	for _, tt := range []struct {
		name  string
		field string
		alias *string
	}{
		{name: "omitted"},
		{name: "null", field: `,"alias":null`},
		{name: "custom", field: `,"alias":"Launch_2026-go"`, alias: new("Launch_2026-go")},
		{name: "empty forwarded for validation", field: `,"alias":""`, alias: new("")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expires := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
			called := false

			service := fakeLinkService{create: func(ctx context.Context, input link.CreateInput) (link.Link, error) {
				called = true

				if ctx == nil || input.Destination != "https://example.com" || input.ExpiresAt == nil || !input.ExpiresAt.Equal(expires) {
					t.Fatalf("unexpected input: %+v", input)
				}

				if (input.Alias == nil) != (tt.alias == nil) || (input.Alias != nil && *input.Alias != *tt.alias) {
					t.Fatalf("unexpected alias: %v", input.Alias)
				}

				code := "random01"

				if input.Alias != nil {
					code = *input.Alias
				}

				return link.Link{ShortCode: code, OriginalURL: input.Destination, CreatedAt: time.Now().UTC(), ExpiresAt: input.ExpiresAt}, nil
			}}

			body := fmt.Sprintf(`{"url":"https://example.com","expiresAt":%q%s}`, expires.Format(time.RFC3339), tt.field)
			req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()
			newTestRouter(service).ServeHTTP(recorder, req)

			if !called || recorder.Code != http.StatusCreated {
				t.Fatalf("expected service call and 201, got %d: %s", recorder.Code, recorder.Body.String())
			}

			var response createLinkResponse

			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}

			wantCode := "random01"

			if tt.alias != nil {
				wantCode = *tt.alias
			}

			if response.ShortCode != wantCode || response.ShortURL != "http://localhost:8080/"+wantCode ||
				response.OriginalURL != "https://example.com" || response.ExpiresAt == nil || !response.ExpiresAt.Equal(expires) {
				t.Fatalf("unexpected response: %+v", response)
			}

			if recorder.Header().Get("Location") != response.ShortURL || recorder.Header().Get("Cache-Control") != "no-store" ||
				recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unexpected headers: %v", recorder.Header())
			}
		})
	}
}

func TestCreateLinkErrorMapping(t *testing.T) {
	for _, tt := range []struct {
		name    string
		err     error
		status  int
		message string
		logged  bool
	}{
		{"invalid alias", link.ErrInvalidAlias, http.StatusBadRequest, link.ErrInvalidAlias.Error(), false},
		{"reserved alias", link.ErrReservedAlias, http.StatusBadRequest, link.ErrReservedAlias.Error(), false},
		{"conflict", link.ErrConflict, http.StatusConflict, link.ErrConflict.Error(), false},
		{"invalid URL", link.ErrInvalidURL, http.StatusBadRequest, link.ErrInvalidURL.Error(), false},
		{"blocked URL", link.ErrBlockedURL, http.StatusBadRequest, link.ErrBlockedURL.Error(), false},
		{"invalid expiration", link.ErrInvalidExpiration, http.StatusBadRequest, link.ErrInvalidExpiration.Error(), false},
		{"unexpected", errors.New("private database details"), http.StatusInternalServerError, "internal server error", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer

			service := fakeLinkService{create: func(context.Context, link.CreateInput) (link.Link, error) {
				return link.Link{}, fmt.Errorf("create: %w", tt.err)
			}}

			router := NewRouter(service, "http://localhost:8080", slog.New(slog.NewJSONHandler(&logs, nil)))

			req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"url":"https://example.com","alias":"Launch"}`))
			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			var response errorResponse

			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}

			if recorder.Code != tt.status || response.Error != tt.message || recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unexpected response: %d, %s", recorder.Code, recorder.Body.String())
			}

			if (logs.Len() > 0) != tt.logged {
				t.Fatalf("unexpected logging: %s", logs.String())
			}
		})
	}
}

func TestCreateLinkRejectsNonStringAlias(t *testing.T) {
	for _, alias := range []string{`123`, `true`, `{}`, `[]`} {
		t.Run(alias, func(t *testing.T) {
			service := fakeLinkService{create: func(context.Context, link.CreateInput) (link.Link, error) {
				t.Fatal("malformed alias reached service")

				return link.Link{}, nil
			}}

			req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"url":"https://example.com","alias":`+alias+`}`))
			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()
			newTestRouter(service).ServeHTTP(recorder, req)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", recorder.Code)
			}
		})
	}
}

// Exercise the real service through the router without a database dependency.
func TestAliasHTTPFlow(t *testing.T) {
	service, err := link.NewService(&aliasRepository{records: make(map[string]link.Link)}, "http://localhost:8080")

	if err != nil {
		t.Fatal(err)
	}

	router := newTestRouter(service)

	for _, alias := range []string{"Launch_2026-go", "launch_2026-go"} {
		destination := "https://example.com/" + alias
		req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(fmt.Sprintf(`{"url":%q,"alias":%q}`, destination, alias)))
		req.Header.Set("Content-Type", "application/json")

		created := httptest.NewRecorder()
		router.ServeHTTP(created, req)

		if created.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", created.Code, created.Body.String())
		}

		redirected := httptest.NewRecorder()
		router.ServeHTTP(redirected, httptest.NewRequest(http.MethodGet, "/"+alias, nil))

		if redirected.Code != http.StatusFound || redirected.Header().Get("Location") != destination || redirected.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected redirect: %d, %v", redirected.Code, redirected.Header())
		}

		duplicate := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(fmt.Sprintf(`{"url":"https://example.com/replacement","alias":%q}`, alias)))
		duplicate.Header.Set("Content-Type", "application/json")

		conflict := httptest.NewRecorder()
		router.ServeHTTP(conflict, duplicate)

		if conflict.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", conflict.Code)
		}

		stillOriginal := httptest.NewRecorder()
		router.ServeHTTP(stillOriginal, httptest.NewRequest(http.MethodGet, "/"+alias, nil))

		if stillOriginal.Header().Get("Location") != destination {
			t.Fatal("duplicate claim changed redirect destination")
		}
	}

	for _, alias := range []string{"", "ab", "HeAlTh", "has space"} {
		req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(fmt.Sprintf(`{"url":"https://example.com","alias":%q}`, alias)))
		req.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("alias %q: expected 400, got %d", alias, recorder.Code)
		}
	}
}

type aliasRepository struct {
	records map[string]link.Link
}

func (repo *aliasRepository) Create(_ context.Context, record link.Link) error {
	if _, exists := repo.records[record.ShortCode]; exists {
		return link.ErrConflict
	}

	repo.records[record.ShortCode] = record

	return nil
}

func (repo *aliasRepository) GetByCode(_ context.Context, code string) (link.Link, error) {
	record, exists := repo.records[code]

	if !exists {
		return link.Link{}, link.ErrNotFound
	}

	return record, nil
}
