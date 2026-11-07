package link

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepository struct {
	records map[string]Link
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
	service := NewService(repo)
	ctx := context.Background()

	created, err := service.Create(
		ctx,
		"https://example.com/page",
		nil,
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
	service := NewService(newFakeRepository())

	_, err := service.Create(
		context.Background(),
		"javascript:alert(1)",
		nil,
	)

	if !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("expected ErrInvalidURL, got %v", err)
	}
}

func TestExpiredLink(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)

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
	service := NewService(repo)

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
