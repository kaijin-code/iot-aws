package provisioning

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	"github.com/aws/aws-sdk-go-v2/service/iot/types"
)

const (
	AmazonRootCA1URL   = "https://www.amazontrust.com/repository/AmazonRootCA1.pem"
	CertFileName       = "certificate.pem.crt"
	PrivateKeyFileName = "private.pem.key"
	RootCAFileName     = "AmazonRootCA1.pem"
	DefaultSecretsDir  = ".local-secrets"
)

var thingNamePattern = regexp.MustCompile(`^[a-zA-Z0-9:_-]{1,128}$`)

type DeviceClient interface {
	CreateThing(ctx context.Context, params *iot.CreateThingInput, optFns ...func(*iot.Options)) (*iot.CreateThingOutput, error)
	CreateKeysAndCertificate(ctx context.Context, params *iot.CreateKeysAndCertificateInput, optFns ...func(*iot.Options)) (*iot.CreateKeysAndCertificateOutput, error)
	AttachPolicy(ctx context.Context, params *iot.AttachPolicyInput, optFns ...func(*iot.Options)) (*iot.AttachPolicyOutput, error)
	AttachThingPrincipal(ctx context.Context, params *iot.AttachThingPrincipalInput, optFns ...func(*iot.Options)) (*iot.AttachThingPrincipalOutput, error)
	DetachThingPrincipal(ctx context.Context, params *iot.DetachThingPrincipalInput, optFns ...func(*iot.Options)) (*iot.DetachThingPrincipalOutput, error)
	UpdateCertificate(ctx context.Context, params *iot.UpdateCertificateInput, optFns ...func(*iot.Options)) (*iot.UpdateCertificateOutput, error)
	DeleteCertificate(ctx context.Context, params *iot.DeleteCertificateInput, optFns ...func(*iot.Options)) (*iot.DeleteCertificateOutput, error)
}

type ProvisionOptions struct {
	ThingName  string
	PolicyName string
	SecretsDir string
	FetchCA    func(ctx context.Context) ([]byte, error)
}

type ProvisionResult struct {
	ThingName      string `json:"thingName"`
	CertificateID  string `json:"certificateId"`
	CertificateARN string `json:"certificateArn"`
	PolicyName     string `json:"policyName"`
	CertPath       string `json:"certPath"`
	PrivateKeyPath string `json:"privateKeyPath"`
	RootCAPath     string `json:"rootCaPath"`
}

func DownloadRootCA(ctx context.Context) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, AmazonRootCA1URL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download root CA: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download root CA: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, fmt.Errorf("download root CA: %w", err)
	}
	if !bytes.Contains(body, []byte("BEGIN CERTIFICATE")) {
		return nil, errors.New("download root CA: invalid certificate content")
	}
	return body, nil
}

func ProvisionDevice(ctx context.Context, client DeviceClient, opts ProvisionOptions) (*ProvisionResult, error) {
	if !thingNamePattern.MatchString(opts.ThingName) {
		return nil, fmt.Errorf("invalid thing name %q", opts.ThingName)
	}
	if opts.PolicyName == "" {
		return nil, errors.New("policy name is required")
	}
	secretsRoot := opts.SecretsDir
	if secretsRoot == "" {
		secretsRoot = DefaultSecretsDir
	}
	dir := filepath.Join(secretsRoot, opts.ThingName)
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("secrets directory %s already exists; refusing to overwrite existing device credentials", dir)
	} else if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("check secrets dir: %w", err)
	}

	fetchCA := opts.FetchCA
	if fetchCA == nil {
		fetchCA = DownloadRootCA
	}
	caPEM, err := fetchCA(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := client.CreateThing(ctx, &iot.CreateThingInput{ThingName: aws.String(opts.ThingName)}); err != nil {
		if !isAPIErrorCode(err, "ResourceAlreadyExistsException") {
			return nil, fmt.Errorf("create thing: %w", err)
		}
	}

	certOut, err := client.CreateKeysAndCertificate(ctx, &iot.CreateKeysAndCertificateInput{
		SetAsActive: true,
	})
	if err != nil {
		return nil, fmt.Errorf("create keys and certificate: %w", err)
	}
	certificateID := aws.ToString(certOut.CertificateId)
	certificateARN := aws.ToString(certOut.CertificateArn)
	certPEM := aws.ToString(certOut.CertificatePem)
	var privateKeyPEM string
	if certOut.KeyPair != nil {
		privateKeyPEM = aws.ToString(certOut.KeyPair.PrivateKey)
	}
	if certificateID == "" || certificateARN == "" || certPEM == "" || privateKeyPEM == "" {
		return nil, errors.New("create keys and certificate returned incomplete data")
	}

	cleanup := func() {
		_, _ = client.DetachThingPrincipal(ctx, &iot.DetachThingPrincipalInput{
			ThingName: aws.String(opts.ThingName),
			Principal: aws.String(certificateARN),
		})
		_, _ = client.UpdateCertificate(ctx, &iot.UpdateCertificateInput{
			CertificateId: aws.String(certificateID),
			NewStatus:     types.CertificateStatusInactive,
		})
		_, _ = client.DeleteCertificate(ctx, &iot.DeleteCertificateInput{
			CertificateId: aws.String(certificateID),
		})
	}

	if _, err := client.AttachPolicy(ctx, &iot.AttachPolicyInput{
		PolicyName: aws.String(opts.PolicyName),
		Target:     aws.String(certificateARN),
	}); err != nil {
		cleanup()
		return nil, fmt.Errorf("attach policy: %w", err)
	}

	if _, err := client.AttachThingPrincipal(ctx, &iot.AttachThingPrincipalInput{
		ThingName: aws.String(opts.ThingName),
		Principal: aws.String(certificateARN),
	}); err != nil {
		cleanup()
		return nil, fmt.Errorf("attach thing principal: %w", err)
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		cleanup()
		return nil, fmt.Errorf("create secrets dir: %w", err)
	}
	certPath := filepath.Join(dir, CertFileName)
	keyPath := filepath.Join(dir, PrivateKeyFileName)
	caPath := filepath.Join(dir, RootCAFileName)

	if err := writeSecretFile(certPath, []byte(certPEM), 0o644); err != nil {
		cleanup()
		return nil, err
	}
	if err := writeSecretFile(keyPath, []byte(privateKeyPEM), 0o600); err != nil {
		cleanup()
		return nil, err
	}
	if err := writeSecretFile(caPath, caPEM, 0o644); err != nil {
		cleanup()
		return nil, err
	}

	return &ProvisionResult{
		ThingName:      opts.ThingName,
		CertificateID:  certificateID,
		CertificateARN: certificateARN,
		PolicyName:     opts.PolicyName,
		CertPath:       certPath,
		PrivateKeyPath: keyPath,
		RootCAPath:     caPath,
	}, nil
}

func writeSecretFile(path string, data []byte, perm os.FileMode) error {
	if err := os.WriteFile(path, data, perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Chmod(path, perm); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	return nil
}
