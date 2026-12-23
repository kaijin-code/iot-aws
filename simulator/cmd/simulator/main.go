package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/iot"
	"github.com/kaijin-code/iot-aws/simulator/internal/device"
	"github.com/kaijin-code/iot-aws/simulator/internal/netx"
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
	fs := flag.NewFlagSet("simulator", flag.ExitOnError)
	secretsDir := fs.String("secrets-dir", device.DefaultSecretsDir, "local device secrets directory")
	region := fs.String("region", defaultRegion, "AWS region for endpoint discovery")
	profile := fs.String("profile", "", "AWS profile for endpoint discovery")
	endpoint := fs.String("endpoint", "", "AWS IoT data endpoint host (default: auto-discover via DescribeEndpoint)")
	interval := fs.Duration("interval", 60*time.Second, "telemetry publish interval")
	count := fs.Int("count", 0, "messages per device before exit (0 = unlimited)")
	disconnectEvery := fs.Duration("disconnect-every", 0, "simulate a disconnect every N duration (0 = disabled)")
	var thingNames stringList
	fs.Var(&thingNames, "thing-name", "thing name(s), repeatable or comma-separated (default: all devices in secrets dir)")
	_ = fs.Parse(os.Args[1:])

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "simulator")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	names := []string(thingNames)
	if len(names) == 0 {
		discovered, err := device.Discover(*secretsDir)
		if err != nil {
			logger.Error("discover devices failed", "error", err)
			os.Exit(1)
		}
		names = discovered
	}
	if len(names) == 0 {
		logger.Error("no devices found", "secrets_dir", *secretsDir)
		os.Exit(1)
	}

	endpointAddr := *endpoint
	if endpointAddr == "" {
		discovered, err := discoverEndpoint(ctx, *region, *profile)
		if err != nil {
			logger.Error("discover endpoint failed", "error", err)
			os.Exit(1)
		}
		endpointAddr = discovered
	}

	logger.Info("simulator starting", "devices", names, "endpoint", endpointAddr, "interval", interval.String(), "count", *count)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	errCh := make(chan error, len(names))
	for _, name := range names {
		wg.Add(1)
		go func(thingName string) {
			defer wg.Done()
			runner, err := device.NewRunner(device.Config{
				ThingName:       thingName,
				SecretsDir:      *secretsDir,
				Endpoint:        endpointAddr,
				Interval:        *interval,
				Count:           *count,
				DisconnectEvery: *disconnectEvery,
			}, logger)
			if err != nil {
				errCh <- fmt.Errorf("%s: %w", thingName, err)
				cancel()
				return
			}
			if err := runner.Run(runCtx); err != nil {
				errCh <- fmt.Errorf("%s: %w", thingName, err)
				cancel()
			}
		}(name)
	}

	wg.Wait()
	close(errCh)
	failed := false
	for err := range errCh {
		logger.Error("device stopped with error", "error", err)
		failed = true
	}
	if failed {
		os.Exit(1)
	}
	logger.Info("simulator stopped")
}

func discoverEndpoint(ctx context.Context, region, profile string) (string, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
		config.WithHTTPClient(netx.NewHTTPClient()),
	}
	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return "", err
	}
	client := iot.NewFromConfig(cfg)
	out, err := client.DescribeEndpoint(ctx, &iot.DescribeEndpointInput{
		EndpointType: aws.String("iot:Data-ATS"),
	})
	if err != nil {
		return "", fmt.Errorf("DescribeEndpoint: %w", err)
	}
	return aws.ToString(out.EndpointAddress), nil
}
