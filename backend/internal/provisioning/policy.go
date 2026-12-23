package provisioning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	"github.com/aws/smithy-go"
)

const DefaultPolicyName = "edgefleet-device-template"

type PolicyClient interface {
	GetPolicy(ctx context.Context, params *iot.GetPolicyInput, optFns ...func(*iot.Options)) (*iot.GetPolicyOutput, error)
	CreatePolicy(ctx context.Context, params *iot.CreatePolicyInput, optFns ...func(*iot.Options)) (*iot.CreatePolicyOutput, error)
	CreatePolicyVersion(ctx context.Context, params *iot.CreatePolicyVersionInput, optFns ...func(*iot.Options)) (*iot.CreatePolicyVersionOutput, error)
	ListPolicyVersions(ctx context.Context, params *iot.ListPolicyVersionsInput, optFns ...func(*iot.Options)) (*iot.ListPolicyVersionsOutput, error)
	DeletePolicyVersion(ctx context.Context, params *iot.DeletePolicyVersionInput, optFns ...func(*iot.Options)) (*iot.DeletePolicyVersionOutput, error)
}

type policyDocument struct {
	Version   string            `json:"Version"`
	Statement []policyStatement `json:"Statement"`
}

type policyStatement struct {
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource []string `json:"Resource"`
}

// BuildDeviceTemplatePolicy builds the shared device policy. The IoT policy
// document has a 2048-character limit, so Connect is bound with the Thing
// policy variable while topic ARNs use ${iot:ClientId}; because Connect only
// allows the Thing Name as ClientId, both resolve to the same per-device name.
func BuildDeviceTemplatePolicy(accountID, region string) (string, error) {
	if accountID == "" || region == "" {
		return "", errors.New("accountID and region are required")
	}
	base := fmt.Sprintf("arn:aws:iot:%s:%s", region, accountID)
	thing := "${iot:Connection.Thing.ThingName}"
	clientID := "${iot:ClientId}"
	shadowBase := base + ":topic/$aws/things/" + clientID + "/shadow/name/config"
	shadowFilterBase := base + ":topicfilter/$aws/things/" + clientID + "/shadow/name/config"

	doc := policyDocument{
		Version: "2012-10-17",
		Statement: []policyStatement{
			{
				Effect:   "Allow",
				Action:   []string{"iot:Connect"},
				Resource: []string{base + ":client/" + thing},
			},
			{
				Effect: "Allow",
				Action: []string{"iot:Publish"},
				Resource: []string{
					base + ":topic/edgefleet/v1/" + clientID + "/telemetry",
					base + ":topic/edgefleet/v1/" + clientID + "/events",
					base + ":topic/edgefleet/v1/" + clientID + "/config/ack",
				},
			},
			{
				Effect: "Allow",
				Action: []string{"iot:Publish"},
				Resource: []string{
					shadowBase + "/get",
					shadowBase + "/update",
				},
			},
			{
				Effect: "Allow",
				Action: []string{"iot:Subscribe"},
				Resource: []string{
					shadowFilterBase + "/get/accepted",
					shadowFilterBase + "/get/rejected",
					shadowFilterBase + "/update/accepted",
					shadowFilterBase + "/update/rejected",
					shadowFilterBase + "/update/delta",
				},
			},
			{
				Effect: "Allow",
				Action: []string{"iot:Receive"},
				Resource: []string{
					shadowBase + "/get/accepted",
					shadowBase + "/get/rejected",
					shadowBase + "/update/accepted",
					shadowBase + "/update/rejected",
					shadowBase + "/update/delta",
				},
			},
		},
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func EnsureDeviceTemplatePolicy(ctx context.Context, client PolicyClient, policyName, accountID, region string) (string, error) {
	desired, err := BuildDeviceTemplatePolicy(accountID, region)
	if err != nil {
		return "", err
	}

	existing, err := client.GetPolicy(ctx, &iot.GetPolicyInput{PolicyName: aws.String(policyName)})
	if err != nil {
		if !isAPIErrorCode(err, "ResourceNotFoundException") {
			return "", fmt.Errorf("get policy: %w", err)
		}
		if _, err := client.CreatePolicy(ctx, &iot.CreatePolicyInput{
			PolicyName:     aws.String(policyName),
			PolicyDocument: aws.String(desired),
		}); err != nil {
			return "", fmt.Errorf("create policy: %w", err)
		}
		return "created", nil
	}

	same, err := policyDocumentsEqual(aws.ToString(existing.PolicyDocument), desired)
	if err == nil && same {
		return "unchanged", nil
	}

	update := func() error {
		_, err := client.CreatePolicyVersion(ctx, &iot.CreatePolicyVersionInput{
			PolicyName:     aws.String(policyName),
			PolicyDocument: aws.String(desired),
			SetAsDefault:   true,
		})
		return err
	}

	if err := update(); err != nil {
		if !isAPIErrorCode(err, "LimitExceededException") {
			return "", fmt.Errorf("update policy: %w", err)
		}
		if err := deleteOldestNonDefaultPolicyVersion(ctx, client, policyName); err != nil {
			return "", fmt.Errorf("update policy: %w", err)
		}
		if err := update(); err != nil {
			return "", fmt.Errorf("update policy: %w", err)
		}
	}
	return "updated", nil
}

func parsePolicyJSON(doc string) (any, error) {
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err == nil {
		return v, nil
	}
	unescaped, err := url.QueryUnescape(doc)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(unescaped), &v); err != nil {
		return nil, err
	}
	return v, nil
}

func policyDocumentsEqual(existing, desired string) (bool, error) {
	existingVal, err := parsePolicyJSON(existing)
	if err != nil {
		return false, err
	}
	desiredVal, err := parsePolicyJSON(desired)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(existingVal, desiredVal), nil
}

func deleteOldestNonDefaultPolicyVersion(ctx context.Context, client PolicyClient, policyName string) error {
	out, err := client.ListPolicyVersions(ctx, &iot.ListPolicyVersionsInput{PolicyName: aws.String(policyName)})
	if err != nil {
		return fmt.Errorf("list policy versions: %w", err)
	}
	var oldestID string
	var oldestTime time.Time
	for _, v := range out.PolicyVersions {
		if v.IsDefaultVersion || v.VersionId == nil || v.CreateDate == nil {
			continue
		}
		if oldestID == "" || v.CreateDate.Before(oldestTime) {
			oldestID = aws.ToString(v.VersionId)
			oldestTime = *v.CreateDate
		}
	}
	if oldestID == "" {
		return errors.New("no non-default policy version available to delete")
	}
	_, err = client.DeletePolicyVersion(ctx, &iot.DeletePolicyVersionInput{
		PolicyName:      aws.String(policyName),
		PolicyVersionId: aws.String(oldestID),
	})
	return err
}

func isAPIErrorCode(err error, code string) bool {
	var ae smithy.APIError
	return errors.As(err, &ae) && ae.ErrorCode() == code
}
