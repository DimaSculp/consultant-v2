package salesboot

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/install"
	"github.com/754studio/consultant-v2/internal/library"
)

//go:embed faq.txt
var faqFS embed.FS

const (
	FixedInstallKey = "ik_754_sales_demo"
	WorkspaceName   = "754Studio Sales"
	SiteName        = "754studio.ru"
	DocTitle        = "754Studio Product FAQ"
)

type Bootstrap struct {
	InstallKey   string   `json:"install_key"`
	Welcome      string   `json:"welcome"`
	StarterChips []string `json:"starter_chips"`
	BotName      string   `json:"bot_name"`
	SiteID       string   `json:"site_id,omitempty"`
	Title        string   `json:"title,omitempty"`
}

type Seeder struct {
	DB      *sql.DB
	Library *library.Service
	mu      sync.Mutex
	ready   bool
	cached  Bootstrap
}

func (s *Seeder) Ensure(ctx context.Context) (Bootstrap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready && s.cached.InstallKey != "" {
		return s.cached, nil
	}
	if s.DB == nil {
		return Bootstrap{}, fmt.Errorf("database unavailable")
	}

	wsID, siteID, err := s.ensureWorkspaceSite(ctx)
	if err != nil {
		return Bootstrap{}, err
	}
	rec := install.Record{
		Key: FixedInstallKey, WorkspaceID: wsID, SiteID: siteID,
		Title: "754", AllowedOrigin: defaultAllowedOrigins(),
	}
	if err := install.NewSQLStore(s.DB).Put(ctx, rec); err != nil {
		return Bootstrap{}, err
	}
	if err := s.ensureFAQ(ctx, wsID, siteID); err != nil {
		slog.Warn("sales faq ingest", "err", err)
	}
	s.ensureTelegramNotify(ctx, wsID)

	s.cached = Bootstrap{
		InstallKey:   FixedInstallKey,
		Welcome:      dialogue.DefaultWelcome,
		StarterChips: append([]string(nil), dialogue.DefaultStarterChips...),
		BotName:      dialogue.AssistantName,
		SiteID:       siteID,
		Title:        "754",
	}
	s.ready = true
	return s.cached, nil
}

func defaultAllowedOrigins() []string {
	origins := []string{
		"http://localhost:3000",
		"http://127.0.0.1:3000",
		"http://46.149.68.193:3000",
	}
	extra := os.Getenv("CORS_ALLOWED_ORIGINS")
	if extra == "" {
		extra = os.Getenv("PUBLIC_FRONTEND_ORIGINS")
	}
	for _, o := range strings.Split(extra, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		dup := false
		for _, existing := range origins {
			if strings.EqualFold(existing, o) {
				dup = true
				break
			}
		}
		if !dup {
			origins = append(origins, o)
		}
	}
	return origins
}

func (s *Seeder) ensureWorkspaceSite(ctx context.Context) (workspaceID, siteID string, err error) {
	err = s.DB.QueryRowContext(ctx, `
		SELECT k.workspace_id::text, k.site_id::text FROM install_keys k
		WHERE k.public_key = $1 LIMIT 1`, FixedInstallKey).Scan(&workspaceID, &siteID)
	if err == nil {
		return workspaceID, siteID, nil
	}

	err = s.DB.QueryRowContext(ctx, `
		INSERT INTO workspaces (name, locale) VALUES ($1, 'ru') RETURNING id::text`, WorkspaceName,
	).Scan(&workspaceID)
	if err != nil {
		return "", "", err
	}
	var tierID string
	_ = s.DB.QueryRowContext(ctx, `SELECT id::text FROM tiers WHERE code = 'business'`).Scan(&tierID)
	if tierID != "" {
		_, _ = s.DB.ExecContext(ctx, `
			INSERT INTO entitlements (workspace_id, tier_id, status, trial_ends_at, current_period_end)
			VALUES ($1::uuid, $2::uuid, 'trial', now() + interval '7 days', now() + interval '7 days')
			ON CONFLICT (workspace_id) DO NOTHING`, workspaceID, tierID)
	}
	siteID, err = install.CreateSite(ctx, s.DB, workspaceID, SiteName)
	if err != nil {
		return "", "", err
	}
	return workspaceID, siteID, nil
}

// ensureTelegramNotify пишет telegram_chat_id в notify sales-воркспейса,
// чтобы заявки с демо-чата снова уходили в Telegram.
func (s *Seeder) ensureTelegramNotify(ctx context.Context, workspaceID string) {
	chatID := strings.TrimSpace(os.Getenv("TELEGRAM_DEFAULT_CHAT_ID"))
	if chatID == "" || s.DB == nil || workspaceID == "" {
		return
	}
	var raw string
	_ = s.DB.QueryRowContext(ctx, `SELECT notify::text FROM workspaces WHERE id = $1::uuid`, workspaceID).Scan(&raw)
	if strings.Contains(raw, `"telegram_chat_id"`) && !strings.Contains(raw, `"telegram_chat_id": ""`) && !strings.Contains(raw, `"telegram_chat_id":""`) {
		return
	}
	_, err := s.DB.ExecContext(ctx, `
		UPDATE workspaces
		SET notify = COALESCE(notify, '{}'::jsonb) || jsonb_build_object('telegram_chat_id', $2::text),
		    updated_at = now()
		WHERE id = $1::uuid`, workspaceID, chatID)
	if err != nil {
		slog.Warn("sales telegram notify seed", "err", err)
		return
	}
	slog.Info("sales telegram notify seeded", "workspace_id", workspaceID)
}

func (s *Seeder) ensureFAQ(ctx context.Context, workspaceID, siteID string) error {
	if s.Library == nil {
		return nil
	}
	// Убираем устаревшие FAQ (с ЮKassa в тексте), чтобы RAG не смешивал версии.
	_, _ = s.DB.ExecContext(ctx, `
		DELETE FROM library_documents
		WHERE workspace_id = $1::uuid AND site_id = $2::uuid
		  AND title IN ('754Studio FAQ', $3)`,
		workspaceID, siteID, DocTitle)

	body, err := faqFS.ReadFile("faq.txt")
	if err != nil {
		return err
	}
	_, err = s.Library.IngestText(ctx, library.IngestFileInput{
		WorkspaceID: workspaceID, SiteID: siteID, Title: DocTitle, Content: string(body),
	})
	return err
}
