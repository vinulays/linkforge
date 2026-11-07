package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssdkdb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	storage "github.com/vinulays/linkforge/internal/storage/dynamodb"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	endpoint := os.Getenv("DYNAMODB_ENDPOINT")
	if endpoint == "" {
		log.Fatal("DYNAMODB_ENDPOINT is required for local initialization")
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	table := os.Getenv("DYNAMODB_TABLE")
	if table == "" {
		table = "linkforge-links"
	}

	log.Printf("initializing DynamoDB table %q at %s", table, endpoint)

	client, err := storage.NewClient(ctx, region, endpoint)
	if err != nil {
		log.Fatal(err)
	}

	_, err = client.CreateTable(ctx, &awssdkdb.CreateTableInput{
		TableName: aws.String(table),
		AttributeDefinitions: []types.AttributeDefinition{
			{
				AttributeName: aws.String("shortCode"),
				AttributeType: types.ScalarAttributeTypeS,
			},
		},
		KeySchema: []types.KeySchemaElement{
			{
				AttributeName: aws.String("shortCode"),
				KeyType:       types.KeyTypeHash,
			},
		},
		BillingMode: types.BillingModePayPerRequest,
	})

	if err != nil {
		if _, ok := errors.AsType[*types.ResourceInUseException](err); ok {
			log.Printf("table %s already exists", table)
			return
		}

		log.Fatal(err)
	}

	log.Printf("created DynamoDB table: %s", table)
}
