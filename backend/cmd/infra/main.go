package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	iottypes "github.com/aws/aws-sdk-go-v2/service/iot/types"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	sqstypes "github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/aws/smithy-go"
	"github.com/kaijin-code/iot-aws/backend/internal/awsx"
)

const (
	defaultRegion                 = "ap-northeast-1"
	queueName                     = "edgefleet-ingest"
	dlqName                       = "edgefleet-ingest-dlq"
	ruleRoleName                  = "edgefleet-iot-rule-role"
	telemetryRuleName             = "edgefleet_telemetry_to_sqs"
	eventsRuleName                = "edgefleet_events_to_sqs"
	configAckRuleName             = "edgefleet_config_ack_to_sqs"
	lifecycleConnectedRuleName    = "edgefleet_lifecycle_connected_to_sqs"
	lifecycleDisconnectedRuleName = "edgefleet_lifecycle_disconnected_to_sqs"
	maxReceiveCount               = 5
)

func main() {
	if len(os.Args) < 2 || os.Args[1] != "ingest" {
		fmt.Fprintln(os.Stderr, "Usage: infra ingest [-region ap-northeast-1] [-profile name]")
		os.Exit(2)
	}

	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	region := fs.String("region", defaultRegion, "AWS region")
	profile := fs.String("profile", "", "AWS profile")
	_ = fs.Parse(os.Args[2:])

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cfg, err := loadAWSConfig(ctx, *region, *profile)
	if err != nil {
		fatal(err)
	}

	sqsClient := awssqs.NewFromConfig(cfg)
	iamClient := iam.NewFromConfig(cfg)
	iotClient := iot.NewFromConfig(cfg)

	dlqURL, dlqARN, err := ensureQueue(ctx, sqsClient, dlqName)
	if err != nil {
		fatal(fmt.Errorf("dlq: %w", err))
	}
	queueURL, queueARN, err := ensureQueue(ctx, sqsClient, queueName)
	if err != nil {
		fatal(fmt.Errorf("queue: %w", err))
	}
	if err := setRedrive(ctx, sqsClient, queueURL, dlqARN); err != nil {
		fatal(fmt.Errorf("redrive: %w", err))
	}

	roleARN, err := ensureRole(ctx, iamClient, ruleRoleName, queueARN)
	if err != nil {
		fatal(fmt.Errorf("rule role: %w", err))
	}

	telemetrySQL := "SELECT *, topic(3) AS thingName, 'telemetry' AS messageType FROM 'edgefleet/v1/+/telemetry'"
	telemetryStatus, err := ensureRule(ctx, iotClient, telemetryRuleName, telemetrySQL, queueURL, roleARN)
	if err != nil {
		fatal(fmt.Errorf("telemetry rule: %w", err))
	}

	eventsSQL := "SELECT *, topic(3) AS thingName, 'event' AS messageType FROM 'edgefleet/v1/+/events'"
	eventsStatus, err := ensureRule(ctx, iotClient, eventsRuleName, eventsSQL, queueURL, roleARN)
	if err != nil {
		fatal(fmt.Errorf("events rule: %w", err))
	}

	configAckSQL := "SELECT *, topic(3) AS thingName, 'config-ack' AS messageType FROM 'edgefleet/v1/+/config/ack'"
	configAckStatus, err := ensureRule(ctx, iotClient, configAckRuleName, configAckSQL, queueURL, roleARN)
	if err != nil {
		fatal(fmt.Errorf("config ack rule: %w", err))
	}

	lifecycleConnectedSQL := "SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType FROM '$aws/events/presence/connected/+'"
	lifecycleConnectedStatus, err := ensureRule(ctx, iotClient, lifecycleConnectedRuleName, lifecycleConnectedSQL, queueURL, roleARN)
	if err != nil {
		fatal(fmt.Errorf("lifecycle connected rule: %w", err))
	}

	lifecycleDisconnectedSQL := "SELECT *, topic(5) AS thingName, 'lifecycle' AS messageType FROM '$aws/events/presence/disconnected/+'"
	lifecycleDisconnectedStatus, err := ensureRule(ctx, iotClient, lifecycleDisconnectedRuleName, lifecycleDisconnectedSQL, queueURL, roleARN)
	if err != nil {
		fatal(fmt.Errorf("lifecycle disconnected rule: %w", err))
	}

	fmt.Printf("dlq:   %s (%s)\n", dlqName, dlqARN)
	fmt.Printf("queue: %s URL=%s ARN=%s\n", queueName, queueURL, queueARN)
	fmt.Printf("role:  %s ARN=%s\n", ruleRoleName, roleARN)
	fmt.Printf("rule:  %s: %s\n", telemetryRuleName, telemetryStatus)
	fmt.Printf("rule:  %s: %s\n", eventsRuleName, eventsStatus)
	fmt.Printf("rule:  %s: %s\n", configAckRuleName, configAckStatus)
	fmt.Printf("rule:  %s: %s\n", lifecycleConnectedRuleName, lifecycleConnectedStatus)
	fmt.Printf("rule:  %s: %s\n", lifecycleDisconnectedRuleName, lifecycleDisconnectedStatus)
	fmt.Printf("dlq url: %s\n", dlqURL)
}

func loadAWSConfig(ctx context.Context, region, profile string) (aws.Config, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
		config.WithHTTPClient(awsx.NewHTTPClient()),
	}
	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}
	return config.LoadDefaultConfig(ctx, opts...)
}

func ensureQueue(ctx context.Context, client *awssqs.Client, name string) (string, string, error) {
	out, err := client.GetQueueUrl(ctx, &awssqs.GetQueueUrlInput{QueueName: aws.String(name)})
	if err != nil {
		if !isAPIErrorCode(err, "AWS.SimpleQueueService.NonExistentQueue") && !isAPIErrorCode(err, "QueueDoesNotExist") {
			return "", "", fmt.Errorf("get queue url: %w", err)
		}
		if _, err := client.CreateQueue(ctx, &awssqs.CreateQueueInput{QueueName: aws.String(name)}); err != nil {
			return "", "", fmt.Errorf("create queue: %w", err)
		}
		out, err = client.GetQueueUrl(ctx, &awssqs.GetQueueUrlInput{QueueName: aws.String(name)})
		if err != nil {
			return "", "", fmt.Errorf("get queue url after create: %w", err)
		}
	}
	queueURL := aws.ToString(out.QueueUrl)

	attrs, err := client.GetQueueAttributes(ctx, &awssqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: []sqstypes.QueueAttributeName{sqstypes.QueueAttributeNameQueueArn},
	})
	if err != nil {
		return "", "", fmt.Errorf("get queue attributes: %w", err)
	}
	queueARN := attrs.Attributes["QueueArn"]
	if queueARN == "" {
		return "", "", errors.New("queue arn not found")
	}
	return queueURL, queueARN, nil
}

func setRedrive(ctx context.Context, client *awssqs.Client, queueURL, dlqARN string) error {
	policy, err := json.Marshal(map[string]string{
		"deadLetterTargetArn": dlqARN,
		"maxReceiveCount":     strconv.Itoa(maxReceiveCount),
	})
	if err != nil {
		return err
	}
	_, err = client.SetQueueAttributes(ctx, &awssqs.SetQueueAttributesInput{
		QueueUrl:   aws.String(queueURL),
		Attributes: map[string]string{"RedrivePolicy": string(policy)},
	})
	return err
}

func ensureRole(ctx context.Context, client *iam.Client, roleName, queueARN string) (string, error) {
	trustPolicy := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"iot.amazonaws.com"},"Action":"sts:AssumeRole"}]}`

	existing, err := client.GetRole(ctx, &iam.GetRoleInput{RoleName: aws.String(roleName)})
	var roleARN string
	if err != nil {
		if !isAPIErrorCode(err, "NoSuchEntity") {
			return "", fmt.Errorf("get role: %w", err)
		}
		created, err := client.CreateRole(ctx, &iam.CreateRoleInput{
			RoleName:                 aws.String(roleName),
			AssumeRolePolicyDocument: aws.String(trustPolicy),
			Description:              aws.String("Allows AWS IoT Rules to send messages to the edgefleet-ingest SQS queue"),
		})
		if err != nil {
			return "", fmt.Errorf("create role: %w", err)
		}
		roleARN = aws.ToString(created.Role.Arn)
	} else {
		roleARN = aws.ToString(existing.Role.Arn)
	}

	policyDoc := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"sqs:SendMessage","Resource":%q}]}`, queueARN)
	if _, err := client.PutRolePolicy(ctx, &iam.PutRolePolicyInput{
		RoleName:       aws.String(roleName),
		PolicyName:     aws.String("edgefleet-iot-rule-send-sqs"),
		PolicyDocument: aws.String(policyDoc),
	}); err != nil {
		return "", fmt.Errorf("put role policy: %w", err)
	}
	return roleARN, nil
}

func ensureRule(ctx context.Context, client *iot.Client, ruleName, sql, queueURL, roleARN string) (string, error) {
	payload := &iottypes.TopicRulePayload{
		Sql:              aws.String(sql),
		AwsIotSqlVersion: aws.String("2016-03-23"),
		RuleDisabled:     aws.Bool(false),
		Description:      aws.String("EdgeFleet ingest rule"),
		Actions: []iottypes.Action{{
			Sqs: &iottypes.SqsAction{
				QueueUrl:  aws.String(queueURL),
				RoleArn:   aws.String(roleARN),
				UseBase64: aws.Bool(false),
			},
		}},
	}

	_, err := client.CreateTopicRule(ctx, &iot.CreateTopicRuleInput{
		RuleName:         aws.String(ruleName),
		TopicRulePayload: payload,
	})
	if err == nil {
		return "created", nil
	}
	if !isAPIErrorCode(err, "ResourceAlreadyExistsException") {
		return "", fmt.Errorf("create rule: %w", err)
	}
	if _, err := client.ReplaceTopicRule(ctx, &iot.ReplaceTopicRuleInput{
		RuleName:         aws.String(ruleName),
		TopicRulePayload: payload,
	}); err != nil {
		return "", fmt.Errorf("replace rule: %w", err)
	}
	return "updated", nil
}

func isAPIErrorCode(err error, code string) bool {
	var ae smithy.APIError
	return errors.As(err, &ae) && ae.ErrorCode() == code
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
