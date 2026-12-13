package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vinulays/linkforge/internal/link"
)

func TestDestinationHTTPFlow(t *testing.T) {
	for i, destination := range []string{
		"https://example.com/Path%20One?q=a+b&next=%2Fpage#part%202",
		"https://example.com/世界?q=café#章",
		"https://xn--bcher-kva.example/path",
		"http://8.8.8.8:8080/path",
		"https://[2606:4700:4700::1111]/path",
	} {
		t.Run(destination, func(t *testing.T) {
			repo := &aliasRepository{records: make(map[string]link.Link)}
			service, err := link.NewService(repo, "https://short.example.org")

			if err != nil {
				t.Fatal(err)
			}

			var logs bytes.Buffer

			router := NewRouter(service, "https://short.example.org", slog.New(slog.NewJSONHandler(&logs, nil)))
			alias := fmt.Sprintf("url-%d", i)
			body, err := json.Marshal(map[string]string{"url": destination, "alias": alias})

			if err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			// Request headers must not decide which hostname belongs to LinkForge.
			req.Host = "example.com"
			created := httptest.NewRecorder()

			router.ServeHTTP(created, req)

			if created.Code != http.StatusCreated {
				t.Fatalf("expected 201, got %d: %s", created.Code, created.Body.String())
			}

			var response createLinkResponse

			if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}

			if response.OriginalURL != destination || response.ShortCode != alias ||
				response.ShortURL != "https://short.example.org/"+alias || repo.records[alias].OriginalURL != destination {
				t.Fatalf("creation changed the URL: %+v", response)
			}

			redirected := httptest.NewRecorder()
			router.ServeHTTP(redirected, httptest.NewRequest(http.MethodGet, "/"+alias, nil))
			location := redirected.Header().Get("Location")

			if redirected.Code != http.StatusFound || redirected.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected redirect: %d, %v", redirected.Code, redirected.Header())
			}

			if strings.Contains(destination, "世界") {
				// net/http escapes non-ASCII bytes when writing Location.
				decoded, err := url.PathUnescape(location)

				if err != nil || decoded != destination {
					t.Fatalf("Unicode redirect changed destination: %q, %v", location, err)
				}
			} else if location != destination {
				t.Fatalf("redirect changed escapes: expected %q, got %q", destination, location)
			}

			if logs.Len() != 0 {
				t.Fatalf("unexpected server error log: %s", logs.String())
			}
		})
	}
}

func TestDestinationHTTPRejections(t *testing.T) {
	for _, tt := range []struct {
		url     string
		message string
	}{
		{"https://user:password@example.com", link.ErrInvalidURL.Error()},
		{"https://example.com:65536", link.ErrInvalidURL.Error()},
		{"https://example.com/%0d%0a", link.ErrInvalidURL.Error()},
		{"https://bücher.example", link.ErrInvalidURL.Error()},
		{"https://example.com/" + strings.Repeat("a", 8192), link.ErrInvalidURL.Error()},
		{"http://localhost:8080/path", link.ErrBlockedURL.Error()},
		{"http://169.254.169.254/latest/meta-data", link.ErrBlockedURL.Error()},
		{"http://[::ffff:7f00:1]", link.ErrBlockedURL.Error()},
		{"https://host.internal", link.ErrBlockedURL.Error()},
		{"http://SHORT.EXAMPLE.ORG.:9000/path", link.ErrBlockedURL.Error()},
	} {
		name := tt.url

		if len(name) > 100 {
			name = "overlong URL"
		}

		t.Run(name, func(t *testing.T) {
			repo := &aliasRepository{records: make(map[string]link.Link)}
			service, err := link.NewService(repo, "https://short.example.org")

			if err != nil {
				t.Fatal(err)
			}

			var logs bytes.Buffer

			router := NewRouter(service, "https://short.example.org", slog.New(slog.NewJSONHandler(&logs, nil)))
			body, err := json.Marshal(map[string]string{"url": tt.url, "alias": "safe-alias"})

			if err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Host = "untrusted.example.com"
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, req)

			var response errorResponse

			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}

			if recorder.Code != http.StatusBadRequest || response.Error != tt.message ||
				recorder.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unexpected response: %d, %s", recorder.Code, recorder.Body.String())
			}

			if logs.Len() != 0 || len(repo.records) != 0 {
				t.Fatalf("rejection logged a server error or wrote a record: %s, %+v", logs.String(), repo.records)
			}
		})
	}
}

func TestLegacyDestinationRedirect(t *testing.T) {
	repo := &aliasRepository{records: map[string]link.Link{
		"legacy": {ShortCode: "legacy", OriginalURL: "http://127.0.0.1/admin", Status: link.StatusActive},
	}}
	service, err := link.NewService(repo, "http://localhost:8080")

	if err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	newTestRouter(service).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/legacy", nil))

	if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "http://127.0.0.1/admin" {
		t.Fatalf("existing redirect changed: %d, %v", recorder.Code, recorder.Header())
	}
}
