package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssdkdb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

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

	t.Run("concurrent alias claims", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		alias := "alias-" + code
		service, err := link.NewService(repo, "https://short.example.org")

		if err != nil {
			t.Fatal(err)
		}

		const contenders = 10

		type outcome struct {
			record link.Link
			err    error
		}

		results := make(chan outcome, contenders)
		start := make(chan struct{})

		var wg sync.WaitGroup

		for i := range contenders {
			wg.Go(func() {
				<-start

				record, err := service.Create(ctx, link.CreateInput{
					Destination: fmt.Sprintf("https://example.com/contender/%d", i),
					Alias:       &alias,
				})

				results <- outcome{record: record, err: err}
			})
		}

		close(start)
		wg.Wait()
		close(results)

		successes, conflicts := 0, 0
		var winner link.Link

		for result := range results {
			switch {
			case result.err == nil:
				successes++
				winner = result.record
			case errors.Is(result.err, link.ErrConflict):
				conflicts++
			default:
				t.Errorf("unexpected claim error: %v", result.err)
			}
		}

		if successes > 0 {
			t.Cleanup(func() {
				cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cleanupCancel()

				_, err := client.DeleteItem(cleanupCtx, &awssdkdb.DeleteItemInput{
					TableName: aws.String(table),
					Key: map[string]types.AttributeValue{
						"shortCode": &types.AttributeValueMemberS{Value: alias},
					},
				})

				if err != nil {
					t.Errorf("clean up alias: %v", err)
				}
			})
		}

		if successes != 1 || conflicts != contenders-1 {
			t.Fatalf("expected one winner and %d conflicts, got %d winners and %d conflicts", contenders-1, successes, conflicts)
		}

		stored, err := repo.GetByCode(ctx, alias)

		if err != nil {
			t.Fatal(err)
		}

		if stored.ShortCode != alias || stored.OriginalURL != winner.OriginalURL {
			t.Fatalf("stored link does not match winner: %+v, winner: %+v", stored, winner)
		}
	})
}
