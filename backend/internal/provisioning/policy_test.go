package provisioning

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	iottypes "github.com/aws/aws-sdk-go-v2/service/iot/types"
	"github.com/aws/smithy-go"
)

type apiErr struct{ code string }

func (e apiErr) Error() string                 { return e.code }
func (e apiErr) ErrorCode() string             { return e.code }
func (e apiErr) ErrorMessage() string          { return e.code }
func (e apiErr) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

type fakePolicyClient struct {
	existingDoc     *string
	getErr          error
	createdDocs     []string
	updatedDocs     []string
	updateCalls     int
	updateErrOnce   error
	setAsDefault    bool
	deletedVersions []string
	versions        []iottypes.PolicyVersion
}

func (f *fakePolicyClient) GetPolicy(_ context.Context, params *iot.GetPolicyInput, _ ...func(*iot.Options)) (*iot.GetPolicyOutput, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return &iot.GetPolicyOutput{
		PolicyName:     params.PolicyName,
		PolicyDocument: f.existingDoc,
	}, nil
}

func (f *fakePolicyClient) CreatePolicy(_ context.Context, params *iot.CreatePolicyInput, _ ...func(*iot.Options)) (*iot.CreatePolicyOutput, error) {
	f.createdDocs = append(f.createdDocs, aws.ToString(params.PolicyDocument))
	return &iot.CreatePolicyOutput{PolicyName: params.PolicyName}, nil
}

func (f *fakePolicyClient) CreatePolicyVersion(_ context.Context, params *iot.CreatePolicyVersionInput, _ ...func(*iot.Options)) (*iot.CreatePolicyVersionOutput, error) {
	f.updateCalls++
	if f.updateCalls == 1 && f.updateErrOnce != nil {
		return nil, f.updateErrOnce
	}
	f.updatedDocs = append(f.updatedDocs, aws.ToString(params.PolicyDocument))
	f.setAsDefault = params.SetAsDefault
	return &iot.CreatePolicyVersionOutput{}, nil
}

func (f *fakePolicyClient) ListPolicyVersions(_ context.Context, _ *iot.ListPolicyVersionsInput, _ ...func(*iot.Options)) (*iot.ListPolicyVersionsOutput, error) {
	return &iot.ListPolicyVersionsOutput{PolicyVersions: f.versions}, nil
}

func (f *fakePolicyClient) DeletePolicyVersion(_ context.Context, params *iot.DeletePolicyVersionInput, _ ...func(*iot.Options)) (*iot.DeletePolicyVersionOutput, error) {
	f.deletedVersions = append(f.deletedVersions, aws.ToString(params.PolicyVersionId))
	return &iot.DeletePolicyVersionOutput{}, nil
}

func TestBuildDeviceTemplatePolicy(t *testing.T) {
	doc, err := BuildDeviceTemplatePolicy("770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(doc) > 2048 {
		t.Fatalf("policy document too large: %d bytes, IoT limit is 2048", len(doc))
	}

	var parsed struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(doc), &parsed); err != nil {
		t.Fatalf("policy is not valid JSON: %v", err)
	}
	if parsed.Version != "2012-10-17" {
		t.Errorf("Version = %q", parsed.Version)
	}

	actions := map[string]bool{}
	resources := map[string]bool{}
	for _, st := range parsed.Statement {
		if st.Effect != "Allow" {
			t.Errorf("effect = %q, want Allow", st.Effect)
		}
		for _, a := range st.Action {
			actions[a] = true
		}
		for _, r := range st.Resource {
			resources[r] = true
			if strings.Contains(r, "*") || strings.Contains(r, "#") {
				t.Errorf("resource must not contain wildcard: %s", r)
			}
			if !strings.Contains(r, "arn:aws:iot:ap-northeast-1:770486708290:") {
				t.Errorf("resource has wrong partition/region/account: %s", r)
			}
		}
	}

	for _, want := range []string{"iot:Connect", "iot:Publish", "iot:Subscribe", "iot:Receive"} {
		if !actions[want] {
			t.Errorf("missing action %s", want)
		}
	}

	thing := "${iot:Connection.Thing.ThingName}"
	clientID := "${iot:ClientId}"
	wantResources := []string{
		"arn:aws:iot:ap-northeast-1:770486708290:client/" + thing,
		"arn:aws:iot:ap-northeast-1:770486708290:topic/edgefleet/v1/" + clientID + "/telemetry",
		"arn:aws:iot:ap-northeast-1:770486708290:topic/edgefleet/v1/" + clientID + "/events",
		"arn:aws:iot:ap-northeast-1:770486708290:topic/edgefleet/v1/" + clientID + "/config/ack",
		"arn:aws:iot:ap-northeast-1:770486708290:topic/$aws/things/" + clientID + "/shadow/name/config/get",
		"arn:aws:iot:ap-northeast-1:770486708290:topic/$aws/things/" + clientID + "/shadow/name/config/update",
		"arn:aws:iot:ap-northeast-1:770486708290:topicfilter/$aws/things/" + clientID + "/shadow/name/config/get/accepted",
		"arn:aws:iot:ap-northeast-1:770486708290:topicfilter/$aws/things/" + clientID + "/shadow/name/config/update/delta",
		"arn:aws:iot:ap-northeast-1:770486708290:topic/$aws/things/" + clientID + "/shadow/name/config/update/delta",
	}
	for _, want := range wantResources {
		if !resources[want] {
			t.Errorf("missing resource %s", want)
		}
	}
}

func TestEnsurePolicyCreatesWhenMissing(t *testing.T) {
	client := &fakePolicyClient{getErr: apiErr{code: "ResourceNotFoundException"}}
	status, err := EnsureDeviceTemplatePolicy(context.Background(), client, DefaultPolicyName, "770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "created" || len(client.createdDocs) != 1 || len(client.updatedDocs) != 0 {
		t.Fatalf("status=%q created=%d updated=%d", status, len(client.createdDocs), len(client.updatedDocs))
	}
}

func TestEnsurePolicyUnchangedWhenEqual(t *testing.T) {
	desired, err := BuildDeviceTemplatePolicy("770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatal(err)
	}
	encoded := url.QueryEscape(desired)
	client := &fakePolicyClient{existingDoc: aws.String(encoded)}

	status, err := EnsureDeviceTemplatePolicy(context.Background(), client, DefaultPolicyName, "770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "unchanged" || client.updateCalls != 0 || len(client.createdDocs) != 0 {
		t.Fatalf("status=%q updateCalls=%d created=%d", status, client.updateCalls, len(client.createdDocs))
	}
}

func TestEnsurePolicyUpdatesWhenDifferent(t *testing.T) {
	client := &fakePolicyClient{existingDoc: aws.String(`{"Version":"2012-10-17","Statement":[]}`)}
	status, err := EnsureDeviceTemplatePolicy(context.Background(), client, DefaultPolicyName, "770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "updated" || client.updateCalls != 1 || !client.setAsDefault {
		t.Fatalf("status=%q updateCalls=%d setAsDefault=%v", status, client.updateCalls, client.setAsDefault)
	}
}

func TestEnsurePolicyHandlesVersionLimit(t *testing.T) {
	now := time.Now()
	client := &fakePolicyClient{
		existingDoc:   aws.String(`{"Version":"2012-10-17","Statement":[]}`),
		updateErrOnce: apiErr{code: "LimitExceededException"},
		versions: []iottypes.PolicyVersion{
			{VersionId: aws.String("2"), IsDefaultVersion: true, CreateDate: aws.Time(now)},
			{VersionId: aws.String("1"), IsDefaultVersion: false, CreateDate: aws.Time(now.Add(-2 * time.Hour))},
			{VersionId: aws.String("3"), IsDefaultVersion: false, CreateDate: aws.Time(now.Add(-1 * time.Hour))},
		},
	}
	status, err := EnsureDeviceTemplatePolicy(context.Background(), client, DefaultPolicyName, "770486708290", "ap-northeast-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "updated" || client.updateCalls != 2 {
		t.Fatalf("status=%q updateCalls=%d", status, client.updateCalls)
	}
	if len(client.deletedVersions) != 1 || client.deletedVersions[0] != "1" {
		t.Fatalf("deletedVersions = %v, want [1]", client.deletedVersions)
	}
}
