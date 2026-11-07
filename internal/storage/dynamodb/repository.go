package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	awssdkdb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/vinulays/linkforge/internal/link"
)

type Repository struct {
	client *awssdkdb.Client
	table  string
}

type linkItem struct {
	ShortCode   string `dynamodbav:"shortCode"`
	OriginalURL string `dynamodbav:"originalUrl"`
	Status      string `dynamodbav:"status"`
	CreatedAt   string `dynamodbav:"createdAt"`
	ExpiresAt   *int64 `dynamodbav:"expiresAt,omitempty"`
}

func NewRepository(
	client *awssdkdb.Client,
	table string,
) *Repository {
	return &Repository{client: client, table: table}
}

func (repository *Repository) Create(
	ctx context.Context,
	record link.Link,
) error {
	item := linkItem{
		ShortCode:   record.ShortCode,
		OriginalURL: record.OriginalURL,
		Status:      record.Status,
		CreatedAt:   record.CreatedAt.UTC().Format(time.RFC3339Nano),
	}

	if record.ExpiresAt != nil {
		expires := record.ExpiresAt.Unix()
		item.ExpiresAt = &expires
	}

	attributes, err := attributevalue.MarshalMap(item)

	if err != nil {
		return fmt.Errorf("marshal link: %w", err)
	}

	_, err = repository.client.PutItem(ctx, &awssdkdb.PutItemInput{
		TableName: aws.String(repository.table),
		Item:      attributes,
		ConditionExpression: aws.String(
			"attribute_not_exists(shortCode)",
		),
	})

	if err != nil {
		if _, ok := errors.AsType[*types.ConditionalCheckFailedException](err); ok {
			return link.ErrConflict
		}

		return fmt.Errorf("put link: %w", err)
	}

	return nil
}

func (repository *Repository) GetByCode(
	ctx context.Context,
	code string,
) (link.Link, error) {
	result, err := repository.client.GetItem(ctx, &awssdkdb.GetItemInput{
		TableName: aws.String(repository.table),
		Key: map[string]types.AttributeValue{
			"shortCode": &types.AttributeValueMemberS{
				Value: code,
			},
		},
		ConsistentRead: aws.Bool(true),
	})

	if err != nil {
		return link.Link{}, fmt.Errorf("get link: %w", err)
	}

	if len(result.Item) == 0 {
		return link.Link{}, link.ErrNotFound
	}

	var item linkItem
	if err := attributevalue.UnmarshalMap(result.Item, &item); err != nil {
		return link.Link{}, fmt.Errorf("unmarshal link: %w", err)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if err != nil {
		return link.Link{}, fmt.Errorf("parse createdAt: %w", err)
	}

	record := link.Link{
		ShortCode:   item.ShortCode,
		OriginalURL: item.OriginalURL,
		Status:      item.Status,
		CreatedAt:   createdAt,
	}

	if item.ExpiresAt != nil {
		expires := time.Unix(*item.ExpiresAt, 0).UTC()
		record.ExpiresAt = &expires
	}

	return record, nil
}
