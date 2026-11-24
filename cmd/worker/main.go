package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/754studio/consultant-v2/internal/appboot"
	"github.com/754studio/consultant-v2/internal/config"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/queue"
	"github.com/hibiken/asynq"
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

	srv, err := queue.NewServer(cfg.RedisURL)
	if err != nil {
		slog.Error("queue server", "err", err)
		os.Exit(1)
	}

	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeIndexDocument, func(ctx context.Context, t *asynq.Task) error {
		var p queue.IndexDocumentPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		slog.Info("index_document", "document_id", p.DocumentID)
		return app.Library.IndexDocument(ctx, p.DocumentID)
	})
	mux.HandleFunc(queue.TypeNotifyInquiry, func(ctx context.Context, t *asynq.Task) error {
		var p queue.NotifyInquiryPayload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return err
		}
		slog.Info("notify_inquiry", "inquiry_id", p.InquiryID)
		return app.Notify.NotifyInquiry(ctx, inquiry.Inquiry{
			ID: p.InquiryID, WorkspaceID: p.WorkspaceID, SiteID: p.SiteID,
			Name: p.Name, Phone: p.Phone, Email: p.Email,
		})
	})

	errCh := make(chan error, 1)
	go func() {
		slog.Info("worker started")
		errCh <- srv.Run(mux)
	}()

	select {
	case <-ctx.Done():
		srv.Shutdown()
	case err := <-errCh:
		if err != nil {
			slog.Error("worker failed", "err", err)
			os.Exit(1)
		}
	}
}
