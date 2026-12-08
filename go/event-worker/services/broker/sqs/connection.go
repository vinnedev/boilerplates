package sqs

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type connection struct {
	client *awssqs.Client
}

func connect(ctx context.Context, cfg Config) (*connection, error) {
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	if awsConfig.Region == "" {
		return nil, fmt.Errorf("%w: region is required, set SQS_REGION or AWS_REGION", ErrInvalidConfig)
	}

	client := awssqs.NewFromConfig(awsConfig, func(options *awssqs.Options) {
		if cfg.Endpoint != "" {
			options.BaseEndpoint = aws.String(cfg.Endpoint)
		}
	})

	return &connection{client: client}, nil
}

func (c *connection) ping(ctx context.Context, queueURLs ...string) error {
	for _, queueURL := range queueURLs {
		_, err := c.client.GetQueueAttributes(ctx, &awssqs.GetQueueAttributesInput{
			QueueUrl:       aws.String(queueURL),
			AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameQueueArn},
		})
		if err != nil {
			return fmt.Errorf("get attributes of %q: %w", queueURL, err)
		}
	}

	return nil
}
