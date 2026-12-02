package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/754studio/consultant-v2/internal/appboot"
	"github.com/754studio/consultant-v2/internal/config"
	"github.com/754studio/consultant-v2/internal/httpapi"
	"github.com/754studio/consultant-v2/internal/notify"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := appboot.Open(ctx, cfg)
	if err != nil {
		slog.Error("boot failed", "err", err)
		os.Exit(1)
	}
	defer app.Close()

	if cfg.TelegramToken != "" && app.API.LinkCodes != nil {
		notify.StartTelegramPoller(ctx, cfg.TelegramToken, app.API.LinkCodes, app.DB)
	}

	mux := httpapi.NewMux(app.API)
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.WithCORS(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("studio listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown failed", "err", err)
		os.Exit(1)
	}
}
