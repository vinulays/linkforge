package dynamodb

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awssdkdb "github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

func NewClient(
	ctx context.Context,
	region string,
	endpoint string,
) (*awssdkdb.Client, error) {
	options := []func(*config.LoadOptions) error{
		config.WithRegion(region),
	}

	// Dummy credentials are only for DynamoDB Local.
	if endpoint != "" {
		options = append(options,
			config.WithCredentialsProvider(
				credentials.NewStaticCredentialsProvider(
					"local", "local", "",
				),
			),
		)
	}

	cfg, err := config.LoadDefaultConfig(ctx, options...)

	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}

	client := awssdkdb.NewFromConfig(cfg, func(options *awssdkdb.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
	})

	return client, nil
}
