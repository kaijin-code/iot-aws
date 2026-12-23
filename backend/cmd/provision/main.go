package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/kaijin-code/iot-aws/backend/internal/awsx"
	"github.com/kaijin-code/iot-aws/backend/internal/provisioning"
)

const defaultRegion = "ap-northeast-1"

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	switch os.Args[1] {
	case "policy":
		runPolicy(ctx, os.Args[2:])
	case "device":
		runDevice(ctx, os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `Usage:
  provision policy [flags]
      创建或更新共享设备模板策略（IoT Policy）

  provision device -thing-name <name> [-thing-name <name2> ...] [flags]
      创建 Thing、X.509 证书，关联设备模板策略，并把证书/私钥/根 CA 保存到本地安全目录
      私钥只保存在本地，不会打印到 stdout

Flags:
  -region       AWS 区域（默认 ap-northeast-1）
  -profile      AWS profile（可选，默认使用默认凭证链）
  -policy       设备模板策略名（默认 edgefleet-device-template）
  -secrets-dir  本地证书目录（默认 .local-secrets）`)
}

func runPolicy(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("policy", flag.ExitOnError)
	region := fs.String("region", defaultRegion, "AWS region")
	profile := fs.String("profile", "", "AWS profile")
	policyName := fs.String("policy", provisioning.DefaultPolicyName, "device template policy name")
	_ = fs.Parse(args)

	cfg, err := loadAWSConfig(ctx, *region, *profile)
	if err != nil {
		fatal(err)
	}
	accountID, err := accountIDFromSTS(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	client := iot.NewFromConfig(cfg)
	status, err := provisioning.EnsureDeviceTemplatePolicy(ctx, client, *policyName, accountID, cfg.Region)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("policy %s: %s (account=%s region=%s)\n", *policyName, status, accountID, cfg.Region)
}

func runDevice(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("device", flag.ExitOnError)
	region := fs.String("region", defaultRegion, "AWS region")
	profile := fs.String("profile", "", "AWS profile")
	policyName := fs.String("policy", provisioning.DefaultPolicyName, "device template policy name")
	secretsDir := fs.String("secrets-dir", provisioning.DefaultSecretsDir, "local secrets directory")
	var thingNames stringList
	fs.Var(&thingNames, "thing-name", "thing name to provision (repeatable or comma-separated)")
	_ = fs.Parse(args)

	if len(thingNames) == 0 {
		fmt.Fprintln(os.Stderr, "at least one -thing-name is required")
		os.Exit(2)
	}

	cfg, err := loadAWSConfig(ctx, *region, *profile)
	if err != nil {
		fatal(err)
	}
	client := iot.NewFromConfig(cfg)

	failed := false
	for _, thingName := range thingNames {
		res, err := provisioning.ProvisionDevice(ctx, client, provisioning.ProvisionOptions{
			ThingName:  thingName,
			PolicyName: *policyName,
			SecretsDir: *secretsDir,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "provision %s failed: %v\n", thingName, err)
			failed = true
			continue
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))
	}
	if failed {
		os.Exit(1)
	}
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

func accountIDFromSTS(ctx context.Context, cfg aws.Config) (string, error) {
	stsClient := sts.NewFromConfig(cfg)
	id, err := stsClient.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", fmt.Errorf("sts GetCallerIdentity: %w", err)
	}
	return aws.ToString(id.Account), nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
