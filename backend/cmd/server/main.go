package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"anime-mvp/backend/internal/config"
	"anime-mvp/backend/internal/db"
	apphttp "anime-mvp/backend/internal/http"
	"go.uber.org/zap"
)

func main() {
	cfg := config.Load()
	if cfg.AppEnv == "production" && (strings.TrimSpace(cfg.JWTSecret) == "" || cfg.JWTSecret == "dev-only-change-me" || cfg.JWTSecret == "local-dev-secret-change-before-deploy") {
		log.Fatal("JWT_SECRET must be set to a non-demo secret in production")
	}
	if cfg.AppEnv == "production" {
		cfg.EnableMockWebhook = false
	}
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatal(err)
	}
	defer logger.Sync()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal("database", zap.Error(err))
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		logger.Fatal("migrations", zap.Error(err))
	}
	handler := apphttp.New(pool, logger, cfg)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: handler, ReadHeaderTimeout: 5 * time.Second}

	go func() {
		logger.Info("server started", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("http server", zap.Error(err))
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if err := srv.Shutdown(shutdown); err != nil {
		logger.Error("shutdown", zap.Error(err))
	}
}
