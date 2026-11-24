package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/billing"
	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/httpapi"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
	"github.com/754studio/consultant-v2/internal/notify"
	"github.com/754studio/consultant-v2/internal/workspace"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	addr := envOr("HTTP_ADDR", ":8080")
	lib := &library.Service{
		Repo:      library.NewMemoryRepository(),
		Embedder:  library.HashEmbedder{},
		ChunkSize: 700,
		Overlap:   100,
	}
	if base := os.Getenv("LLM_BASE_URL"); base != "" {
		lib.Embedder = &llm.Client{
			BaseURL:    base,
			APIKey:     os.Getenv("LLM_API_KEY"),
			EmbedModel: envOr("LLM_EMBED_MODEL", "text-embedding-3-small"),
			ChatModel:  envOr("LLM_CHAT_MODEL", "gpt-5.6-luna"),
		}
	}

	var chat dialogue.ChatLLM = llm.FakeChat{Reply: "I can help based on the knowledge library."}
	if base := os.Getenv("LLM_BASE_URL"); base != "" {
		chat = &llm.Client{
			BaseURL:   base,
			APIKey:    os.Getenv("LLM_API_KEY"),
			ChatModel: envOr("LLM_CHAT_MODEL", "gpt-5.6-luna"),
		}
	}

	allow := &allowance.Service{}
	emailCh := &notify.MemoryChannel{ChannelName: "email"}
	notifySvc := &notify.Service{Channels: []notify.Channel{emailCh}}
	api := &httpapi.API{
		Workspace: &workspace.Service{Repo: workspace.NewMemoryRepository()},
		Dialogue:  &dialogue.Service{Library: lib, LLM: chat, Allowance: allow},
		Inquiry:   &inquiry.Service{Notifier: notifySvc},
		Billing:   billing.NewService(),
		Installs:  httpapi.NewInstallStore(),
		Studio:    httpapi.NewStudioSettings(),
	}
	if os.Getenv("DATABASE_URL") != "" {
		slog.Info("DATABASE_URL present; SQL repositories not switched yet — process still uses memory stores")
	}

	mux := httpapi.NewMux(api)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("studio listening", "addr", addr)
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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
