package shadow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	"github.com/aws/aws-sdk-go-v2/service/iotdataplane"
	"github.com/aws/smithy-go"
	"github.com/kaijin-code/iot-aws/backend/internal/awsx"
)

var (
	ErrNotFound        = errors.New("shadow not found")
	ErrVersionConflict = errors.New("shadow version conflict")
)

type Document struct {
	Version int64                      `json:"version"`
	State   map[string]json.RawMessage `json:"state"`
}

type Client struct {
	cfg aws.Config
	mu  sync.Mutex
	api *iotdataplane.Client
}

func New(ctx context.Context, region, profile string) (*Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
		awsconfig.WithHTTPClient(awsx.NewHTTPClient()),
	}
	if profile != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(profile))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return &Client{cfg: cfg}, nil
}

func (c *Client) dataClient(ctx context.Context) (*iotdataplane.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.api != nil {
		return c.api, nil
	}

	iotClient := iot.NewFromConfig(c.cfg)
	endpoint, err := iotClient.DescribeEndpoint(ctx, &iot.DescribeEndpointInput{
		EndpointType: aws.String("iot:Data-ATS"),
	})
	if err != nil {
		return nil, fmt.Errorf("describe data endpoint: %w", err)
	}
	baseEndpoint := "https://" + aws.ToString(endpoint.EndpointAddress)
	c.api = iotdataplane.NewFromConfig(c.cfg, func(o *iotdataplane.Options) {
		o.BaseEndpoint = aws.String(baseEndpoint)
	})
	return c.api, nil
}

func (c *Client) GetThingShadow(ctx context.Context, thingName, shadowName string) (*Document, error) {
	api, err := c.dataClient(ctx)
	if err != nil {
		return nil, err
	}
	out, err := api.GetThingShadow(ctx, &iotdataplane.GetThingShadowInput{
		ThingName:  aws.String(thingName),
		ShadowName: aws.String(shadowName),
	})
	if err != nil {
		if isAPIErrorCode(err, "ResourceNotFoundException") {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return decodeDocument(out.Payload)
}

func (c *Client) UpdateThingShadow(ctx context.Context, thingName, shadowName string, payload []byte) (*Document, error) {
	api, err := c.dataClient(ctx)
	if err != nil {
		return nil, err
	}
	out, err := api.UpdateThingShadow(ctx, &iotdataplane.UpdateThingShadowInput{
		ThingName:  aws.String(thingName),
		ShadowName: aws.String(shadowName),
		Payload:    payload,
	})
	if err != nil {
		if isAPIErrorCode(err, "VersionConflictException") || isAPIErrorCode(err, "ConflictException") {
			return nil, ErrVersionConflict
		}
		return nil, err
	}
	return decodeDocument(out.Payload)
}

func decodeDocument(payload []byte) (*Document, error) {
	var doc Document
	if err := json.Unmarshal(payload, &doc); err != nil {
		return nil, fmt.Errorf("decode shadow document: %w", err)
	}
	return &doc, nil
}

func isAPIErrorCode(err error, code string) bool {
	var ae smithy.APIError
	return errors.As(err, &ae) && ae.ErrorCode() == code
}
