package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
)

func main() {
	zerolog.TimeFieldFormat = time.RFC3339
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()

	app, err := NewApp("./config.json", logger)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to initialize app")
	}
	defer app.Close()

	cfg := app.Config()
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: app.Router(),
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info().Int("port", cfg.Server.Port).Msg("server starting")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal().Err(err).Msg("server error")
		}
	}()

	for sig := range sigCh {
		switch sig {
		case syscall.SIGHUP:
			logger.Info().Msg("SIGHUP received, reloading config")
			newCfg, err := app.Reload()
			if err != nil {
				logger.Error().Err(err).Msg("failed to reload config")
				continue
			}
			logger.Info().Int("apps_count", len(newCfg.Apps)).Msg("config reloaded")
		case syscall.SIGINT, syscall.SIGTERM:
			logger.Info().Msg("shutting down")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				logger.Error().Err(err).Msg("graceful shutdown failed")
			}
			return
		}
	}
}
