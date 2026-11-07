package dynamodb

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/vinulays/linkforge/internal/link"
	"github.com/vinulays/linkforge/internal/shortcode"
)

func TestRepositoryIntegration(t *testing.T) {
	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("DYNAMODB_ENDPOINT not set")
	}

	ctx := context.Background()

	client, err := NewClient(ctx, "us-east-1", endpoint)
	if err != nil {
		t.Fatal(err)
	}

	table := os.Getenv("DYNAMODB_TABLE")
	if table == "" {
		table = "linkforge-links"
	}

	repo := NewRepository(client, table)

	code, err := shortcode.GenerateDefault()
	if err != nil {
		t.Fatal(err)
	}

	record := link.Link{
		ShortCode:   code,
		OriginalURL: "https://example.com",
		Status:      link.StatusActive,
		CreatedAt:   time.Now().UTC(),
	}

	t.Run("create link", func(t *testing.T) {
		if err := repo.Create(ctx, record); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("retrieve link", func(t *testing.T) {
		got, err := repo.GetByCode(ctx, code)
		if err != nil {
			t.Fatal(err)
		}

		if got.OriginalURL != record.OriginalURL {
			t.Errorf(
				"expected %s, got %s",
				record.OriginalURL,
				got.OriginalURL,
			)
		}
	})

	t.Run("prevent duplicate", func(t *testing.T) {
		err := repo.Create(ctx, record)

		if !errors.Is(err, link.ErrConflict) {
			t.Errorf("expected conflict, got %v", err)
		}
	})

	t.Run("missing link", func(t *testing.T) {
		_, err := repo.GetByCode(ctx, "missing-"+code)

		if !errors.Is(err, link.ErrNotFound) {
			t.Errorf("expected not found, got %v", err)
		}
	})
}
