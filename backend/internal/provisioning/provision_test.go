package provisioning

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	iottypes "github.com/aws/aws-sdk-go-v2/service/iot/types"
)

type fakeDeviceClient struct {
	createThingErr    error
	createCertErr     error
	attachPolicyErr   error
	attachThingErr    error
	createThingCalls  int
	createCertCalls   int
	attachedPolicy    string
	attachedTarget    string
	attachedThing     string
	attachedPrincipal string
	detachedPrincipal string
	updatedStatus     []iottypes.CertificateStatus
	deletedCerts      []string
}

func newFakeDeviceClient() *fakeDeviceClient {
	return &fakeDeviceClient{}
}

const (
	testCertPEM = "-----BEGIN CERTIFICATE-----\ncert\n-----END CERTIFICATE-----\n"
	testKeyPEM  = "-----BEGIN PRIVATE KEY-----\nkey\n-----END PRIVATE KEY-----\n"
	testCAPEM   = "-----BEGIN CERTIFICATE-----\nca\n-----END CERTIFICATE-----\n"
	testCertID  = "cert-1"
	testCertARN = "arn:aws:iot:ap-northeast-1:770486708290:cert/cert-1"
)

func (f *fakeDeviceClient) CreateThing(_ context.Context, params *iot.CreateThingInput, _ ...func(*iot.Options)) (*iot.CreateThingOutput, error) {
	f.createThingCalls++
	if f.createThingErr != nil {
		return nil, f.createThingErr
	}
	return &iot.CreateThingOutput{ThingName: params.ThingName}, nil
}

func (f *fakeDeviceClient) CreateKeysAndCertificate(_ context.Context, _ *iot.CreateKeysAndCertificateInput, _ ...func(*iot.Options)) (*iot.CreateKeysAndCertificateOutput, error) {
	f.createCertCalls++
	if f.createCertErr != nil {
		return nil, f.createCertErr
	}
	return &iot.CreateKeysAndCertificateOutput{
		CertificateId:  aws.String(testCertID),
		CertificateArn: aws.String(testCertARN),
		CertificatePem: aws.String(testCertPEM),
		KeyPair: &iottypes.KeyPair{
			PrivateKey: aws.String(testKeyPEM),
			PublicKey:  aws.String("public-key"),
		},
	}, nil
}

func (f *fakeDeviceClient) AttachPolicy(_ context.Context, params *iot.AttachPolicyInput, _ ...func(*iot.Options)) (*iot.AttachPolicyOutput, error) {
	if f.attachPolicyErr != nil {
		return nil, f.attachPolicyErr
	}
	f.attachedPolicy = aws.ToString(params.PolicyName)
	f.attachedTarget = aws.ToString(params.Target)
	return &iot.AttachPolicyOutput{}, nil
}

func (f *fakeDeviceClient) AttachThingPrincipal(_ context.Context, params *iot.AttachThingPrincipalInput, _ ...func(*iot.Options)) (*iot.AttachThingPrincipalOutput, error) {
	if f.attachThingErr != nil {
		return nil, f.attachThingErr
	}
	f.attachedThing = aws.ToString(params.ThingName)
	f.attachedPrincipal = aws.ToString(params.Principal)
	return &iot.AttachThingPrincipalOutput{}, nil
}

func (f *fakeDeviceClient) DetachThingPrincipal(_ context.Context, params *iot.DetachThingPrincipalInput, _ ...func(*iot.Options)) (*iot.DetachThingPrincipalOutput, error) {
	f.detachedPrincipal = aws.ToString(params.Principal)
	return &iot.DetachThingPrincipalOutput{}, nil
}

func (f *fakeDeviceClient) UpdateCertificate(_ context.Context, params *iot.UpdateCertificateInput, _ ...func(*iot.Options)) (*iot.UpdateCertificateOutput, error) {
	f.updatedStatus = append(f.updatedStatus, params.NewStatus)
	return &iot.UpdateCertificateOutput{}, nil
}

func (f *fakeDeviceClient) DeleteCertificate(_ context.Context, params *iot.DeleteCertificateInput, _ ...func(*iot.Options)) (*iot.DeleteCertificateOutput, error) {
	f.deletedCerts = append(f.deletedCerts, aws.ToString(params.CertificateId))
	return &iot.DeleteCertificateOutput{}, nil
}

func fakeFetchCA(_ context.Context) ([]byte, error) {
	return []byte(testCAPEM), nil
}

func TestProvisionDeviceSuccess(t *testing.T) {
	client := newFakeDeviceClient()
	secretsDir := t.TempDir()

	res, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: secretsDir,
		FetchCA:    fakeFetchCA,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.ThingName != "ef-sim-temp-001" || res.CertificateID != testCertID || res.CertificateARN != testCertARN {
		t.Errorf("unexpected result: %+v", res)
	}
	if client.attachedPolicy != DefaultPolicyName || client.attachedTarget != testCertARN {
		t.Errorf("policy not attached: policy=%q target=%q", client.attachedPolicy, client.attachedTarget)
	}
	if client.attachedThing != "ef-sim-temp-001" || client.attachedPrincipal != testCertARN {
		t.Errorf("thing principal not attached: thing=%q principal=%q", client.attachedThing, client.attachedPrincipal)
	}
	if len(client.updatedStatus) != 0 || len(client.deletedCerts) != 0 {
		t.Error("no cleanup should happen on success")
	}

	dir := filepath.Join(secretsDir, "ef-sim-temp-001")
	assertFileContent(t, filepath.Join(dir, CertFileName), testCertPEM)
	assertFileContent(t, filepath.Join(dir, PrivateKeyFileName), testKeyPEM)
	assertFileContent(t, filepath.Join(dir, RootCAFileName), testCAPEM)
}

func TestProvisionDeviceThingAlreadyExists(t *testing.T) {
	client := newFakeDeviceClient()
	client.createThingErr = apiErr{code: "ResourceAlreadyExistsException"}

	_, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: t.TempDir(),
		FetchCA:    fakeFetchCA,
	})
	if err != nil {
		t.Fatalf("existing thing should be tolerated, got error: %v", err)
	}
	if client.createThingCalls != 1 || client.createCertCalls != 1 {
		t.Errorf("calls: createThing=%d createCert=%d", client.createThingCalls, client.createCertCalls)
	}
}

func TestProvisionDeviceInvalidInput(t *testing.T) {
	client := newFakeDeviceClient()
	if _, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "bad/name",
		PolicyName: DefaultPolicyName,
		SecretsDir: t.TempDir(),
		FetchCA:    fakeFetchCA,
	}); err == nil {
		t.Fatal("expected error for invalid thing name")
	}
	if _, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: "",
		SecretsDir: t.TempDir(),
		FetchCA:    fakeFetchCA,
	}); err == nil {
		t.Fatal("expected error for empty policy name")
	}
	if client.createThingCalls != 0 || client.createCertCalls != 0 {
		t.Error("no AWS calls should happen for invalid input")
	}
}

func TestProvisionDeviceRefusesExistingSecrets(t *testing.T) {
	secretsDir := t.TempDir()
	existingDir := filepath.Join(secretsDir, "ef-sim-temp-001")
	if err := os.MkdirAll(existingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingDir, PrivateKeyFileName), []byte("old-key"), 0o600); err != nil {
		t.Fatal(err)
	}

	client := newFakeDeviceClient()
	_, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: secretsDir,
		FetchCA:    fakeFetchCA,
	})
	if err == nil {
		t.Fatal("expected error when secrets already exist")
	}
	if client.createThingCalls != 0 || client.createCertCalls != 0 {
		t.Error("no AWS calls should happen when refusing to overwrite local secrets")
	}
	assertFileContent(t, filepath.Join(existingDir, PrivateKeyFileName), "old-key")
}

func TestProvisionDeviceCleansUpWhenAttachPolicyFails(t *testing.T) {
	client := newFakeDeviceClient()
	client.attachPolicyErr = errors.New("access denied")

	secretsDir := t.TempDir()
	_, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: secretsDir,
		FetchCA:    fakeFetchCA,
	})
	if err == nil {
		t.Fatal("expected attach policy error")
	}
	if client.attachedThing != "" {
		t.Error("AttachThingPrincipal should not be called after AttachPolicy failure")
	}
	if len(client.updatedStatus) != 1 || client.updatedStatus[0] != iottypes.CertificateStatusInactive {
		t.Errorf("certificate should be deactivated, got %v", client.updatedStatus)
	}
	if len(client.deletedCerts) != 1 || client.deletedCerts[0] != testCertID {
		t.Errorf("certificate should be deleted, got %v", client.deletedCerts)
	}
	if _, statErr := os.Stat(filepath.Join(secretsDir, "ef-sim-temp-001")); !os.IsNotExist(statErr) {
		t.Error("secrets directory should not be created on failure")
	}
}

func TestProvisionDeviceCleansUpWhenAttachThingFails(t *testing.T) {
	client := newFakeDeviceClient()
	client.attachThingErr = errors.New("boom")

	secretsDir := t.TempDir()
	_, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: secretsDir,
		FetchCA:    fakeFetchCA,
	})
	if err == nil {
		t.Fatal("expected attach thing principal error")
	}
	if client.detachedPrincipal != testCertARN {
		t.Errorf("certificate should be detached, got %q", client.detachedPrincipal)
	}
	if len(client.updatedStatus) != 1 || client.updatedStatus[0] != iottypes.CertificateStatusInactive {
		t.Errorf("certificate should be deactivated, got %v", client.updatedStatus)
	}
	if len(client.deletedCerts) != 1 || client.deletedCerts[0] != testCertID {
		t.Errorf("certificate should be deleted, got %v", client.deletedCerts)
	}
}

func TestProvisionDeviceFailsWhenRootCADownloadFails(t *testing.T) {
	client := newFakeDeviceClient()
	secretsDir := t.TempDir()
	_, err := ProvisionDevice(context.Background(), client, ProvisionOptions{
		ThingName:  "ef-sim-temp-001",
		PolicyName: DefaultPolicyName,
		SecretsDir: secretsDir,
		FetchCA: func(context.Context) ([]byte, error) {
			return nil, errors.New("network down")
		},
	})
	if err == nil {
		t.Fatal("expected error when CA download fails")
	}
	if client.createThingCalls != 0 || client.createCertCalls != 0 {
		t.Error("no AWS calls should happen when CA download fails")
	}
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("content of %s = %q, want %q", path, string(got), want)
	}
}
