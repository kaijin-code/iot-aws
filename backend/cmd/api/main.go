package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kaijin-code/iot-aws/backend/internal/config"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/auth"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/configjobs"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/devices"
	"github.com/kaijin-code/iot-aws/backend/internal/modules/telemetry"
	shadowclient "github.com/kaijin-code/iot-aws/backend/internal/platform/aws/shadow"
	"github.com/kaijin-code/iot-aws/backend/internal/platform/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config failed", "error", err)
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

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogger(logger))

	r.GET("/health", func(c *gin.Context) {
		pingCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "db": "error"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "ok"})
	})

	repo := auth.NewPostgresRepository(pool)
	svc := auth.NewService(repo, cfg.SessionTTL)
	handler := auth.NewHandler(svc, cfg.CookieName, cfg.CookieSecure, cfg.SessionTTL)
	mw := auth.NewMiddleware(svc, cfg.CookieName)

	api := r.Group("/api/v1")
	handler.Register(api, mw.RequireAuth())

	deviceRepo := devices.NewPostgresRepository(pool)
	deviceSvc := devices.NewService(deviceRepo)
	deviceHandler := devices.NewHandler(deviceSvc)
	deviceHandler.Register(api, mw.RequireAuth(), auth.RequireRoles("admin"))

	shadowClient, err := shadowclient.New(ctx, cfg.AWSRegion, "")
	if err != nil {
		logger.Error("init shadow client failed", "error", err)
		os.Exit(1)
	}
	configJobRepo := configjobs.NewPostgresRepository(pool)
	configJobSvc := configjobs.NewService(configJobRepo, shadowClient)
	configJobHandler := configjobs.NewHandler(configJobSvc)
	configJobHandler.Register(api, mw.RequireAuth(), auth.RequireRoles("admin", "operator"))

	telemetryRepo := telemetry.NewPostgresRepository(pool)
	telemetrySvc := telemetry.NewService(telemetryRepo)
	telemetryHandler := telemetry.NewHandler(telemetrySvc)
	telemetryHandler.Register(api, mw.RequireAuth())

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		logger.Info("api listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("api server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	logger.Info("api stopped")
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Info("http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
		)
	}
}
