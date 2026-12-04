package appboot

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/billing"
	"github.com/754studio/consultant-v2/internal/checkout"
	"github.com/754studio/consultant-v2/internal/commerce"
	"github.com/754studio/consultant-v2/internal/config"
	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/httpapi"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/install"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
	"github.com/754studio/consultant-v2/internal/notify"
	"github.com/754studio/consultant-v2/internal/queue"
	"github.com/754studio/consultant-v2/internal/salesboot"
	"github.com/754studio/consultant-v2/internal/store"
	"github.com/754studio/consultant-v2/internal/workspace"
)

type App struct {
	Cfg      config.Config
	DB       *sql.DB
	Queue    *queue.Client
	API      *httpapi.API
	Library  *library.Service
	Notify   *notify.Platform
	Dialogue *dialogue.Service
}

func Open(ctx context.Context, cfg config.Config) (*App, error) {
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	db, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := (&store.Migrator{DB: db}).Up(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	q, err := queue.NewClient(cfg.RedisURL)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	var embedder library.Embedder = library.HashEmbedder{}
	var chat dialogue.ChatLLM = llm.FakeChat{Reply: "Могу помочь по материалам из базы знаний."}
	if cfg.LLMEnabled() {
		client := &llm.Client{
			BaseURL: cfg.LLMBaseURL, APIKey: cfg.LLMAPIKey,
			ChatModel: cfg.LLMChatModel, EmbedModel: cfg.LLMEmbedModel,
		}
		embedder = client
		chat = client
		slog.Info("llm enabled", "base_url", cfg.LLMBaseURL, "chat_model", cfg.LLMChatModel)
	} else {
		slog.Warn("llm disabled; using hash embedder and fake chat")
	}

	wsRepo := workspace.NewSQLRepository(db)
	lib := &library.Service{
		Repo: library.NewSQLRepository(db), Embedder: embedder,
		Queue: q, ChunkSize: 700, Overlap: 100,
	}
	ws := &workspace.Service{Repo: wsRepo}
	platform := &notify.Platform{
		TelegramToken:         cfg.TelegramToken,
		TelegramDefaultChatID: cfg.TelegramDefaultChatID,
		MaxToken:              cfg.MaxBotToken,
		MailHost:              cfg.MailSMTPHost, MailPort: cfg.MailSMTPPort,
		MailUser: cfg.MailSMTPUser, MailPass: cfg.MailSMTPPass, MailFrom: cfg.MailFrom,
		Settings: wsRepo,
	}
	inq := &inquiry.Service{Store: inquiry.NewSQLStore(db), Queue: q, Notifier: platform}
	bill := &billing.Service{
		Store: billing.NewSQLStore(db), ReturnURL: cfg.PublicBaseURL + "/billing/return",
		Providers: map[string]billing.ProviderClient{},
	}
	if cfg.YooKassaShopID != "" && cfg.YooKassaSecret != "" {
		bill.Providers["kassa"] = &billing.YooKassaClient{ShopID: cfg.YooKassaShopID, Secret: cfg.YooKassaSecret}
	}
	if cfg.TBankTerminal != "" && cfg.TBankPassword != "" {
		bill.Providers["tbank"] = &billing.TBankClient{TerminalKey: cfg.TBankTerminal, Password: cfg.TBankPassword}
	}

	allow := &allowance.Service{DB: db}

	// Hackathon day: replace StubCheckoutProvider with MCPYooKassaProvider here.
	stubPay := checkout.NewStubCheckoutProvider(cfg.PublicBaseURL)
	var payProvider checkout.CheckoutProvider = stubPay
	commerceSvc := &commerce.Service{
		Repo: commerce.NewRepository(db), Checkout: payProvider,
	}

	dlg := &dialogue.Service{Library: lib, LLM: chat, Allowance: allow, Commerce: commerceSvc}

	sales := &salesboot.Seeder{DB: db, Library: lib}
	if _, err := sales.Ensure(ctx); err != nil {
		slog.Warn("sales bootstrap seed", "err", err)
	}

	api := &httpapi.API{
		Workspace:     ws,
		Dialogue:      dlg,
		Inquiry:       inq,
		Billing:       bill,
		Allowance:     allow,
		Installs:      httpapi.NewInstallStore(),
		InstallSQL:    install.NewSQLStore(db),
		Studio:        httpapi.NewStudioSettings(),
		DB:            db,
		LinkCodes:     &notify.LinkCodeStore{DB: db},
		MaxToken:      cfg.MaxBotToken,
		TelegramToken: cfg.TelegramToken,
		Library:       lib,
		Commerce:      commerceSvc,
		CheckoutStub:  stubPay,
		Sales:         sales,
	}

	return &App{Cfg: cfg, DB: db, Queue: q, API: api, Library: lib, Notify: platform, Dialogue: dlg}, nil
}

func (a *App) Close() {
	if a.Queue != nil {
		_ = a.Queue.Close()
	}
	if a.DB != nil {
		_ = a.DB.Close()
	}
}
