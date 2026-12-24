package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kaijin-code/iot-aws/backend/internal/config"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/configjobs"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/ingest"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/presence"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
	"github.com/kaijin-code/iot-aws/backend/internal/platform/aws/sqs"
	"github.com/kaijin-code/iot-aws/backend/internal/platform/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "worker")
	slog.SetDefault(logger)

	cfg, err := config.LoadWorker()
	if err != nil {
		logger.Error("load worker config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect database failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	consumer, err := sqs.New(ctx, cfg.AWSRegion, cfg.QueueURL, cfg.QueueName)
	if err != nil {
		logger.Error("init sqs consumer failed", "error", err)
		os.Exit(1)
	}

	shadowClient, err := shadowclient.New(ctx, cfg.AWSRegion, "")
	if err != nil {
		logger.Error("init shadow client failed", "error", err)
		os.Exit(1)
	}
	publisher := configjobs.NewPublisher(pool, shadowClient, logger)
	go publisher.Run(ctx)
	watcher := configjobs.NewTimeoutWatcher(pool, cfg.ConfigAckTimeout, cfg.TimeoutScanInterval, logger)
	go watcher.Run(ctx)
	presenceWatcher := presence.NewWatcher(pool, cfg.HeartbeatTimeout, cfg.ConnectionScanInterval, logger)
	go presenceWatcher.Run(ctx)

	processor := ingest.NewProcessor(ingest.NewPostgresStore(pool))
	logger.Info("worker started", "region", cfg.AWSRegion, "queue_url", consumer.QueueURL(), "max_messages", cfg.MaxMessages, "wait_seconds", cfg.WaitTimeSeconds)

	for {
		if ctx.Err() != nil {
			break
		}

		messages, err := consumer.Receive(ctx, cfg.MaxMessages, cfg.WaitTimeSeconds)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logger.Error("receive messages failed", "error", err)
			if !sleepCtx(ctx, 2*time.Second) {
				break
			}
			continue
		}

		for _, msg := range messages {
			res, processErr := processor.Process(ctx, msg.Body)
			if processErr != nil {
				logger.Error("process message failed (will retry)",
					"message_id", msg.ID, "error", processErr)
				continue
			}

			logger.Info("message processed",
				"message_id", msg.ID,
				"outcome", string(res.Outcome),
				"message_type", res.MessageType,
				"thing_name", res.ThingName,
				"event_id", res.EventID,
				"reason", res.Reason,
			)

			if err := consumer.Delete(ctx, msg.ReceiptHandle); err != nil && ctx.Err() == nil {
				logger.Warn("delete message failed", "message_id", msg.ID, "error", err)
			}
		}
	}

	logger.Info("worker stopped")
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
