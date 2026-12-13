package link

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakeRepository struct {
	records     map[string]Link
	createCalls int
	createErr   error
}

func newTestService(t testing.TB, repo Repository) *Service {
	t.Helper()

	service, err := NewService(repo, "https://short.example.org")

	if err != nil {
		t.Fatal(err)
	}

	return service
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		records: make(map[string]Link),
	}
}

func (f *fakeRepository) Create(
	_ context.Context,
	record Link,
) error {
	f.createCalls++

	if f.createErr != nil {
		return f.createErr
	}

	if _, exists := f.records[record.ShortCode]; exists {
		return ErrConflict
	}

	f.records[record.ShortCode] = record

	return nil
}

func (f *fakeRepository) GetByCode(
	_ context.Context,
	code string,
) (Link, error) {
	record, exists := f.records[code]

	if !exists {
		return Link{}, ErrNotFound
	}

	return record, nil
}

func TestCreateAndResolve(t *testing.T) {
	repo := newFakeRepository()
	service := newTestService(t, repo)
	ctx := context.Background()

	created, err := service.Create(
		ctx,
		CreateInput{Destination: "https://example.com/page"},
	)

	if err != nil {
		t.Fatal(err)
	}

	resolved, err := service.Resolve(ctx, created.ShortCode)

	if err != nil {
		t.Fatal(err)
	}

	if resolved.OriginalURL != created.OriginalURL {
		t.Errorf("resolved URL does not match created URL")
	}
}

func TestCreateRejectsInvalidURL(t *testing.T) {
	service := newTestService(t, newFakeRepository())

	_, err := service.Create(
		context.Background(),
		CreateInput{Destination: "javascript:alert(1)"},
	)

	if !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("expected ErrInvalidURL, got %v", err)
	}
}

func TestExpiredLink(t *testing.T) {
	repo := newFakeRepository()
	service := newTestService(t, repo)

	expired := time.Now().Add(-time.Hour)

	repo.records["expired"] = Link{
		ShortCode:   "expired",
		OriginalURL: "https://example.com",
		Status:      StatusActive,
		ExpiresAt:   &expired,
	}

	_, err := service.Resolve(context.Background(), "expired")

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDisabledLink(t *testing.T) {
	repo := newFakeRepository()
	service := newTestService(t, repo)

	repo.records["disabled"] = Link{
		ShortCode:   "disabled",
		OriginalURL: "https://example.com",
		Status:      StatusDisabled,
	}

	_, err := service.Resolve(context.Background(), "disabled")

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCreateCustomAliases(t *testing.T) {
	repo := newFakeRepository()
	service := newTestService(t, repo)

	service.generateCode = func() (string, error) {
		t.Fatal("custom aliases must not generate codes")

		return "", nil
	}

	expires := time.Now().UTC().Add(time.Hour)

	for _, alias := range []string{"abc", strings.Repeat("a", 32), "Launch", "launch", "News_2026-go", "-_a"} {
		t.Run(alias, func(t *testing.T) {
			input := CreateInput{Destination: "https://example.com/" + alias, Alias: &alias, ExpiresAt: &expires}
			before := time.Now().UTC()

			created, err := service.Create(context.Background(), input)

			if err != nil {
				t.Fatal(err)
			}

			if created.ShortCode != alias || created.OriginalURL != input.Destination ||
				created.Status != StatusActive || created.ExpiresAt == nil || !created.ExpiresAt.Equal(expires) ||
				created.CreatedAt.Before(before) || created.CreatedAt.After(time.Now().UTC()) {
				t.Fatalf("unexpected created link: %+v", created)
			}

			resolved, err := service.Resolve(context.Background(), alias)

			if err != nil || resolved.OriginalURL != input.Destination {
				t.Fatalf("resolve: %+v, %v", resolved, err)
			}
		})
	}
}

func TestCreateRejectsInvalidAliases(t *testing.T) {
	aliases := []string{"", "ab", strings.Repeat("a", 33), " abc", "abc ", "a b", "a/b", "a?b", "a#b", "a%b", "a.b", "a+b", "a\tb", "a\nb", "a\rb", "a\x00b", "café", "你好世界"}

	for _, alias := range aliases {
		t.Run(fmt.Sprintf("%q", alias), func(t *testing.T) {
			repo := newFakeRepository()
			service := newTestService(t, repo)

			_, err := service.Create(context.Background(), CreateInput{Destination: "https://example.com", Alias: &alias})

			if !errors.Is(err, ErrInvalidAlias) {
				t.Fatalf("expected invalid alias, got %v", err)
			}

			if repo.createCalls != 0 {
				t.Fatal("invalid alias reached storage")
			}
		})
	}
}

func TestCreateRejectsReservedAliases(t *testing.T) {
	for _, name := range []string{"api", "health", "ready", "metrics", "admin"} {
		for _, alias := range []string{name, strings.ToUpper(name), strings.ToUpper(name[:1]) + name[1:]} {
			t.Run(alias, func(t *testing.T) {
				repo := newFakeRepository()

				_, err := newTestService(t, repo).Create(context.Background(), CreateInput{Destination: "https://example.com", Alias: &alias})

				if !errors.Is(err, ErrReservedAlias) || repo.createCalls != 0 {
					t.Fatalf("expected reserved alias without storage calls, got %v (%d calls)", err, repo.createCalls)
				}
			})
		}
	}
}

func TestCreateAliasConflict(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(fmt.Sprintf("expired=%t", expired), func(t *testing.T) {
			repo := newFakeRepository()
			service := newTestService(t, repo)

			service.generateCode = func() (string, error) {
				t.Fatal("alias conflict must not generate a replacement")

				return "", nil
			}

			alias := "Launch"

			original, err := service.Create(context.Background(), CreateInput{Destination: "https://example.com/original", Alias: &alias})

			if err != nil {
				t.Fatal(err)
			}

			if expired {
				past := time.Now().Add(-time.Hour)
				original.ExpiresAt = &past
				repo.records[alias] = original
			}

			_, err = service.Create(context.Background(), CreateInput{Destination: "https://example.com/replacement", Alias: &alias})

			if !errors.Is(err, ErrConflict) || repo.createCalls != 2 {
				t.Fatalf("expected one conflicting write, got %v (%d total writes)", err, repo.createCalls)
			}

			if repo.records[alias] != original {
				t.Fatal("conflicting write modified the original link")
			}
		})
	}
}

func TestCreateGeneratedCodeRetries(t *testing.T) {
	repo := newFakeRepository()
	repo.records["occupied"] = Link{ShortCode: "occupied", OriginalURL: "https://example.com/original"}

	service := newTestService(t, repo)
	candidates := []string{"HeAlTh", "occupied", "newCode1"}
	generated := 0

	service.generateCode = func() (string, error) {
		if generated >= len(candidates) {
			t.Fatal("unexpected extra generation")
		}

		code := candidates[generated]
		generated++

		return code, nil
	}

	created, err := service.Create(context.Background(), CreateInput{Destination: "https://example.com"})

	if err != nil || created.ShortCode != "newCode1" || generated != 3 || repo.createCalls != 2 {
		t.Fatalf("unexpected allocation: %+v, %v, generated=%d, writes=%d", created, err, generated, repo.createCalls)
	}

	if repo.records["occupied"].OriginalURL != "https://example.com/original" {
		t.Fatal("collision overwrote existing record")
	}
}

func TestCreateGeneratedCodeExhaustion(t *testing.T) {
	for _, code := range []string{"ADMIN", "occupied"} {
		t.Run(code, func(t *testing.T) {
			repo := newFakeRepository()
			repo.records["occupied"] = Link{ShortCode: "occupied"}

			service := newTestService(t, repo)
			generated := 0

			service.generateCode = func() (string, error) {
				generated++

				return code, nil
			}

			_, err := service.Create(context.Background(), CreateInput{Destination: "https://example.com"})

			if err == nil || errors.Is(err, ErrConflict) || generated != maxCreateAttempts {
				t.Fatalf("expected bounded allocation failure, got %v (%d attempts)", err, generated)
			}

			wantWrites := maxCreateAttempts

			if code == "ADMIN" {
				wantWrites = 0
			}

			if repo.createCalls != wantWrites {
				t.Fatalf("expected %d writes, got %d", wantWrites, repo.createCalls)
			}
		})
	}
}

func TestCreateCancellationAndStorageErrors(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(fmt.Sprintf("custom=%t", custom), func(t *testing.T) {
			input := CreateInput{Destination: "https://example.com"}
			alias := "custom"

			if custom {
				input.Alias = &alias
			}

			t.Run("canceled", func(t *testing.T) {
				repo := newFakeRepository()
				service := newTestService(t, repo)

				service.generateCode = func() (string, error) {
					t.Fatal("canceled request generated a code")

					return "", nil
				}

				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				_, err := service.Create(ctx, input)

				if !errors.Is(err, context.Canceled) || repo.createCalls != 0 {
					t.Fatalf("expected cancellation without writes, got %v (%d writes)", err, repo.createCalls)
				}
			})

			t.Run("storage error", func(t *testing.T) {
				repo := newFakeRepository()
				failure := errors.New("storage unavailable")
				repo.createErr = failure

				_, err := newTestService(t, repo).Create(context.Background(), input)

				if !errors.Is(err, failure) || err == failure || repo.createCalls != 1 {
					t.Fatalf("expected wrapped storage error without retry, got %v (%d writes)", err, repo.createCalls)
				}
			})
		})
	}
}

func TestCreateGeneratorError(t *testing.T) {
	repo := newFakeRepository()
	service := newTestService(t, repo)
	failure := errors.New("generator unavailable")
	service.generateCode = func() (string, error) { return "", failure }

	_, err := service.Create(context.Background(), CreateInput{Destination: "https://example.com"})

	if !errors.Is(err, failure) || err == failure || repo.createCalls != 0 {
		t.Fatalf("expected wrapped generator error without writes, got %v (%d writes)", err, repo.createCalls)
	}
}

func TestCreateRejectsPastExpiration(t *testing.T) {
	repo := newFakeRepository()
	past := time.Now().Add(-time.Hour)

	_, err := newTestService(t, repo).Create(context.Background(), CreateInput{Destination: "https://example.com", ExpiresAt: &past})

	if !errors.Is(err, ErrInvalidExpiration) || repo.createCalls != 0 {
		t.Fatalf("expected invalid expiration without writes, got %v (%d writes)", err, repo.createCalls)
	}
}
