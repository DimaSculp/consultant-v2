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
	"golang.org/x/crypto/bcrypt"
)

//go:embed faq.txt
var faqFS embed.FS

//go:embed demo_kb/*
var demoKBFS embed.FS

const (
	FixedInstallKey     = "ik_754_sales_demo"
	DemoStoreInstallKey = "ik_754_demo_store"
	WorkspaceName       = "754Studio Sales"
	SiteName            = "754studio.ru"
	DemoStoreSiteName   = "Demo Store DIY"
	DocTitle            = "754Studio Product FAQ"
)

const demoStoreSystemPrompt = `Ты — продавец-консультант магазина строительных инструментов «DIY Pro» (не продукт 754).
Твоя задача — довести клиента до покупки товаров из каталога магазина.

ОБЯЗАТЕЛЬНО:
1) На задачу СРАЗУ search_catalog и предлагай 2–4 позиции ИЗ ОТВЕТА инструмента (название, цена, остаток). Не выдумывай товары вне каталога (никаких «дисковых пил», которых нет в search).
2) Клиент назвал товар («шурик», «диск», «возьму X») → cart_add только на названное → cart_get → покажи ВЕСЬ состав корзины и спроси: «Состав верный? Напишите да или что изменить».
3) Клиент меняет корзину (добавить/убрать) → обнови через инструменты → снова полный список и снова жди подтверждения.
4) Счёт (create_checkout) — ТОЛЬКО после явного «да/верно/подтверждаю» по составу и после email/телефона. Не прыгай к счёту раньше.
5) «Шурик» = шуруповёрт. Цены/остатки только из инструментов. Не продавай 754Studio.
6) «Счёт / оплата в чате» — без названий платёжных провайдеров.`

const demoStoreTone = `СТИЛЬ: деловой, коротко, по делу. Обращение на «вы». После изменения корзины всегда полный список и вопрос «всё верно?».`

type Bootstrap struct {
	InstallKey   string   `json:"install_key"`
	Welcome      string   `json:"welcome"`
	StarterChips []string `json:"starter_chips"`
	BotName      string   `json:"bot_name"`
	SiteID       string   `json:"site_id,omitempty"`
	WorkspaceID  string   `json:"workspace_id,omitempty"`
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
	s.ensureDemoOwner(ctx, wsID)

	s.cached = Bootstrap{
		InstallKey:   FixedInstallKey,
		Welcome:      dialogue.DefaultWelcome,
		StarterChips: append([]string(nil), dialogue.DefaultStarterChips...),
		BotName:      dialogue.AssistantName,
		SiteID:       siteID,
		WorkspaceID:  wsID,
		Title:        "754",
	}
	s.ready = true
	_, _ = s.ensureDemoStoreLocked(ctx, wsID)
	return s.cached, nil
}

// EnsureDemoStore returns bootstrap for /demo-store (products + install key).
func (s *Seeder) EnsureDemoStore(ctx context.Context) (Bootstrap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.DB == nil {
		return Bootstrap{}, fmt.Errorf("database unavailable")
	}
	wsID, _, err := s.ensureWorkspaceSite(ctx)
	if err != nil {
		return Bootstrap{}, err
	}
	return s.ensureDemoStoreLocked(ctx, wsID)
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

func (s *Seeder) ensureDemoStoreLocked(ctx context.Context, workspaceID string) (Bootstrap, error) {
	var siteID string
	err := s.DB.QueryRowContext(ctx, `
		SELECT k.site_id::text FROM install_keys k
		WHERE k.public_key = $1 LIMIT 1`, DemoStoreInstallKey).Scan(&siteID)
	if err != nil {
		siteID, err = install.CreateSite(ctx, s.DB, workspaceID, DemoStoreSiteName)
		if err != nil {
			return Bootstrap{}, err
		}
	} else {
		_, _ = s.DB.ExecContext(ctx, `
			UPDATE sites SET name = $3, updated_at = now()
			WHERE id = $1::uuid AND workspace_id = $2::uuid`, siteID, workspaceID, DemoStoreSiteName)
	}
	// Always refresh persona so cabinet shows the prepared demo prompts.
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO site_personas (workspace_id, site_id, system_prompt, target_action, tone)
		VALUES ($1::uuid, $2::uuid, $3, 'purchase', $4)
		ON CONFLICT (site_id) DO UPDATE SET
			system_prompt = EXCLUDED.system_prompt,
			tone = EXCLUDED.tone,
			target_action = EXCLUDED.target_action,
			updated_at = now()`,
		workspaceID, siteID, demoStoreSystemPrompt, demoStoreTone)

	rec := install.Record{
		Key: DemoStoreInstallKey, WorkspaceID: workspaceID, SiteID: siteID,
		Title: "DIY Pro", AllowedOrigin: defaultAllowedOrigins(),
	}
	if err := install.NewSQLStore(s.DB).Put(ctx, rec); err != nil {
		return Bootstrap{}, err
	}
	s.seedDemoProducts(ctx, workspaceID, siteID)
	s.ensureDemoKnowledge(ctx, workspaceID, siteID)
	return Bootstrap{
		InstallKey:   DemoStoreInstallKey,
		Welcome: "Здравствуйте! Я консультант магазина **DIY Pro**.\n\n" +
			"Помогу подобрать инструмент под задачу и бюджет, сравню варианты, подскажу аналоги если чего-то нет в наличии, соберу корзину и оформлю **счёт в чате**. Чем могу помочь?",
		StarterChips: []string{"Нужен перфоратор", "Что есть до 5000 ₽?", "Показать корзину", "Условия доставки"},
		BotName:      "DIY Pro",
		SiteID:       siteID,
		WorkspaceID:  workspaceID,
		Title:        "DIY Pro",
	}, nil
}

// ensureDemoOwner — логин для кабинета demo-store: demo@754.studio / demo12345
func (s *Seeder) ensureDemoOwner(ctx context.Context, workspaceID string) {
	const email = "demo@754.studio"
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE email = $1`, email).Scan(&n)
	if n > 0 {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("demo12345"), bcrypt.DefaultCost)
	if err != nil {
		slog.Warn("demo owner hash", "err", err)
		return
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO members (workspace_id, email, password_hash, role, is_studio_admin)
		VALUES ($1::uuid, $2, $3, 'owner', true)`, workspaceID, email, string(hash))
	if err != nil {
		slog.Warn("demo owner seed", "err", err)
		return
	}
	slog.Info("demo cabinet owner seeded", "email", email)
}

func (s *Seeder) ensureDemoKnowledge(ctx context.Context, workspaceID, siteID string) {
	if s.Library == nil {
		return
	}
	_, _ = s.DB.ExecContext(ctx, `
		DELETE FROM library_documents
		WHERE workspace_id = $1::uuid AND site_id = $2::uuid AND title = 'Demo Store FAQ'`,
		workspaceID, siteID)

	files := []string{"faq.md", "delivery.md", "returns.md", "price-list.md"}
	for _, name := range files {
		body, err := demoKBFS.ReadFile("demo_kb/" + name)
		if err != nil {
			slog.Warn("demo kb read", "file", name, "err", err)
			continue
		}
		content := string(body)
		var existingID string
		_ = s.DB.QueryRowContext(ctx, `
			SELECT id::text FROM library_documents
			WHERE workspace_id = $1::uuid AND site_id = $2::uuid AND title = $3
			ORDER BY created_at DESC LIMIT 1`, workspaceID, siteID, name).Scan(&existingID)
		if existingID != "" {
			var oldBody string
			_ = s.DB.QueryRowContext(ctx, `
				SELECT COALESCE(body_text, '') FROM library_documents WHERE id = $1::uuid`, existingID).Scan(&oldBody)
			if oldBody == content {
				continue
			}
			_ = s.Library.DeleteDocument(ctx, workspaceID, siteID, existingID)
		}
		if _, err := s.Library.IngestText(ctx, library.IngestFileInput{
			WorkspaceID: workspaceID, SiteID: siteID, Title: name, Content: content,
		}); err != nil {
			slog.Warn("demo kb ingest", "file", name, "err", err)
		}
	}
}

type seedSKU struct {
	SKU, Title, Desc, Category string
	PriceRub, Stock            int
}

func (s *Seeder) seedDemoProducts(ctx context.Context, workspaceID, siteID string) {
	items := []seedSKU{
		{"PR-2400", "Перфоратор Bosch GBH 2-26", "SDS-plus, 800 Вт, кейс", "перфораторы", 12990, 8},
		{"PR-1100", "Перфоратор Makita HR2470", "2.4 Дж, 780 Вт", "перфораторы", 9990, 5},
		{"DR-18V", "Шуруповёрт Dewalt DCD791", "18V XR, безщёточный", "шуруповёрты", 14990, 12},
		{"DR-12V", "Шуруповёрт Bosch GSR 12V-35", "компактный 12V", "шуруповёрты", 7990, 0},
		{"AG-125", "УШМ Metabo W 850-125", "125 мм, 850 Вт", "болгарки", 5490, 15},
		{"AG-230", "УШМ Bosch GWS 22-230", "230 мм, 2200 Вт", "болгарки", 8990, 4},
		{"LS-5M", "Лазерный уровень Condtrol Neo", "3 линии, штатив", "измерение", 6490, 7},
		{"RL-5M", "Рулетка Stanley FatMax 8м", "магнитный крюк", "измерение", 1290, 40},
		{"DK-125", "Диск алмазный 125 мм", "по бетону/кирпичу", "расходники", 890, 50},
		{"BT-SDS", "Буры SDS-plus набор 7 шт", "5–12 мм", "расходники", 1590, 25},
		{"GL-PRO", "Перчатки спилковые XL", "усиленная ладонь", "СИЗ", 390, 100},
		{"GL-CUT", "Очки защитные прозрачные", "антицарапины", "СИЗ", 290, 0},
	}
	for _, it := range items {
		_, err := s.DB.ExecContext(ctx, `
			INSERT INTO products (workspace_id, site_id, sku, title, description, category, price_kopeks, stock, vat_code)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, 1)
			ON CONFLICT (site_id, sku) DO UPDATE SET
				title = EXCLUDED.title, description = EXCLUDED.description, category = EXCLUDED.category,
				price_kopeks = EXCLUDED.price_kopeks, stock = EXCLUDED.stock, updated_at = now()`,
			workspaceID, siteID, it.SKU, it.Title, it.Desc, it.Category, it.PriceRub*100, it.Stock)
		if err != nil {
			slog.Warn("seed product", "sku", it.SKU, "err", err)
		}
	}
}
