package sqs

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/kaijin-code/iot-aws/backend/internal/awsx"
)

type Message struct {
	ID            string
	ReceiptHandle string
	Body          string
}

type Consumer struct {
	client   *awssqs.Client
	queueURL string
}

func New(ctx context.Context, region, queueURL, queueName string) (*Consumer, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(region),
		awsconfig.WithHTTPClient(awsx.NewHTTPClient()),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := awssqs.NewFromConfig(cfg)

	if queueURL == "" {
		out, err := client.GetQueueUrl(ctx, &awssqs.GetQueueUrlInput{
			QueueName: aws.String(queueName),
		})
		if err != nil {
			return nil, fmt.Errorf("get queue url for %s: %w", queueName, err)
		}
		queueURL = aws.ToString(out.QueueUrl)
	}
	return &Consumer{client: client, queueURL: queueURL}, nil
}

func (c *Consumer) QueueURL() string { return c.queueURL }

func (c *Consumer) Receive(ctx context.Context, maxMessages, waitSeconds int32) ([]Message, error) {
	out, err := c.client.ReceiveMessage(ctx, &awssqs.ReceiveMessageInput{
		QueueUrl:            aws.String(c.queueURL),
		MaxNumberOfMessages: maxMessages,
		WaitTimeSeconds:     waitSeconds,
	})
	if err != nil {
		return nil, err
	}
	messages := make([]Message, 0, len(out.Messages))
	for _, m := range out.Messages {
		messages = append(messages, Message{
			ID:            aws.ToString(m.MessageId),
			ReceiptHandle: aws.ToString(m.ReceiptHandle),
			Body:          aws.ToString(m.Body),
		})
	}
	return messages, nil
}

func (c *Consumer) Delete(ctx context.Context, receiptHandle string) error {
	_, err := c.client.DeleteMessage(ctx, &awssqs.DeleteMessageInput{
		QueueUrl:      aws.String(c.queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	})
	return err
}
