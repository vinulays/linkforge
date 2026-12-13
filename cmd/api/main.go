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

	"github.com/vinulays/linkforge/internal/config"
	httpapi "github.com/vinulays/linkforge/internal/http"
	"github.com/vinulays/linkforge/internal/link"
	"github.com/vinulays/linkforge/internal/storage/dynamodb"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("application stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()

	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	defer stop()

	dbClient, err := dynamodb.NewClient(
		ctx,
		cfg.AWSRegion,
		cfg.DynamoDBEndpoint,
	)

	if err != nil {
		return err
	}

	repository := dynamodb.NewRepository(
		dbClient,
		cfg.DynamoDBTable,
	)

	service, err := link.NewService(repository, cfg.BaseURL)

	if err != nil {
		return err
	}

	router := httpapi.NewRouter(
		service,
		cfg.BaseURL,
		logger,
	)

	server := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		logger.Info(
			"starting LinkForge HTTP server",
			"port", cfg.HTTPPort,
			"environment", cfg.Environment,
		)

		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")

	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}

		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}

	logger.Info("HTTP server stopped gracefully")

	return nil
}
