package install

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type Record struct {
	Key           string
	WorkspaceID   string
	SiteID        string
	AllowedOrigin []string
	Title         string
}

type SQLStore struct {
	DB *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{DB: db} }

func (s *SQLStore) Put(ctx context.Context, rec Record) error {
	var keyID string
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO install_keys (workspace_id, site_id, public_key, status)
		VALUES ($1::uuid, $2::uuid, $3, 'active')
		ON CONFLICT (public_key) DO UPDATE SET status = 'active', updated_at = now()
		RETURNING id::text`, rec.WorkspaceID, rec.SiteID, rec.Key).Scan(&keyID)
	if err != nil {
		return err
	}
	origins, _ := json.Marshal(rec.AllowedOrigin)
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO install_configs (workspace_id, site_id, title, allowed_origins)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
		ON CONFLICT (site_id) DO UPDATE SET title = EXCLUDED.title, allowed_origins = EXCLUDED.allowed_origins, updated_at = now()`,
		rec.WorkspaceID, rec.SiteID, nullTitle(rec.Title), string(origins))
	return err
}

func (s *SQLStore) Get(ctx context.Context, key string) (Record, error) {
	var rec Record
	var origins []byte
	err := s.DB.QueryRowContext(ctx, `
		SELECT k.public_key, k.workspace_id::text, k.site_id::text, COALESCE(c.title, 'Консультант'), COALESCE(c.allowed_origins, '[]'::jsonb)
		FROM install_keys k
		LEFT JOIN install_configs c ON c.site_id = k.site_id
		WHERE k.public_key = $1 AND k.status = 'active'`, key,
	).Scan(&rec.Key, &rec.WorkspaceID, &rec.SiteID, &rec.Title, &origins)
	if err != nil {
		return Record{}, err
	}
	_ = json.Unmarshal(origins, &rec.AllowedOrigin)
	return rec, nil
}

func (s *SQLStore) EnsureDemoInstall(ctx context.Context, workspaceID, siteID, key string) error {
	return s.Put(ctx, Record{
		Key: key, WorkspaceID: workspaceID, SiteID: siteID,
		Title: "Консультант", AllowedOrigin: nil,
	})
}

// SiteSummary — сайт кабинета с install key.
type SiteSummary struct {
	SiteID         string   `json:"site_id"`
	Name           string   `json:"name"`
	Title          string   `json:"title"`
	InstallKey     string   `json:"install_key,omitempty"`
	AllowedOrigins []string `json:"allowed_origins"`
	CreatedAt      string   `json:"created_at,omitempty"`
	SystemPrompt   string   `json:"system_prompt,omitempty"`
	Tone           string   `json:"tone,omitempty"`
	TargetAction   string   `json:"target_action,omitempty"`
}

func (s *SQLStore) ListSites(ctx context.Context, workspaceID string) ([]SiteSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT s.id::text, s.name,
		       COALESCE(c.title, 'Консультант'),
		       COALESCE(k.public_key, ''),
		       COALESCE(c.allowed_origins, '[]'::jsonb),
		       s.created_at::text
		FROM sites s
		LEFT JOIN install_configs c ON c.site_id = s.id
		LEFT JOIN LATERAL (
			SELECT public_key FROM install_keys
			WHERE site_id = s.id AND status = 'active'
			ORDER BY created_at DESC LIMIT 1
		) k ON true
		WHERE s.workspace_id = $1::uuid
		ORDER BY s.created_at ASC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SiteSummary
	for rows.Next() {
		var it SiteSummary
		var origins []byte
		if err := rows.Scan(&it.SiteID, &it.Name, &it.Title, &it.InstallKey, &origins, &it.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(origins, &it.AllowedOrigins)
		if it.AllowedOrigins == nil {
			it.AllowedOrigins = []string{}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *SQLStore) GetSite(ctx context.Context, workspaceID, siteID string) (SiteSummary, error) {
	var it SiteSummary
	var origins []byte
	err := s.DB.QueryRowContext(ctx, `
		SELECT s.id::text, s.name,
		       COALESCE(c.title, 'Консультант'),
		       COALESCE(k.public_key, ''),
		       COALESCE(c.allowed_origins, '[]'::jsonb),
		       s.created_at::text,
		       COALESCE(p.system_prompt, ''),
		       COALESCE(p.tone, ''),
		       COALESCE(p.target_action, 'inquiry')
		FROM sites s
		LEFT JOIN install_configs c ON c.site_id = s.id
		LEFT JOIN site_personas p ON p.site_id = s.id
		LEFT JOIN LATERAL (
			SELECT public_key FROM install_keys
			WHERE site_id = s.id AND status = 'active'
			ORDER BY created_at DESC LIMIT 1
		) k ON true
		WHERE s.workspace_id = $1::uuid AND s.id = $2::uuid`, workspaceID, siteID,
	).Scan(&it.SiteID, &it.Name, &it.Title, &it.InstallKey, &origins, &it.CreatedAt, &it.SystemPrompt, &it.Tone, &it.TargetAction)
	if err != nil {
		return SiteSummary{}, err
	}
	_ = json.Unmarshal(origins, &it.AllowedOrigins)
	if it.AllowedOrigins == nil {
		it.AllowedOrigins = []string{}
	}
	return it, nil
}

// LoadPersona returns site_personas for install turns.
func LoadPersona(ctx context.Context, db *sql.DB, workspaceID, siteID string) (systemPrompt, tone, targetAction string, err error) {
	err = db.QueryRowContext(ctx, `
		SELECT COALESCE(system_prompt, ''), COALESCE(tone, ''), COALESCE(target_action, 'inquiry')
		FROM site_personas
		WHERE workspace_id = $1::uuid AND site_id = $2::uuid`, workspaceID, siteID,
	).Scan(&systemPrompt, &tone, &targetAction)
	return
}

func (s *SQLStore) UpdatePersona(ctx context.Context, workspaceID, siteID, systemPrompt, tone, targetAction string) error {
	if targetAction == "" {
		targetAction = "inquiry"
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO site_personas (workspace_id, site_id, system_prompt, target_action, tone)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		ON CONFLICT (site_id) DO UPDATE SET
			system_prompt = COALESCE(NULLIF(EXCLUDED.system_prompt, ''), site_personas.system_prompt),
			tone = COALESCE(NULLIF(EXCLUDED.tone, ''), site_personas.tone),
			target_action = EXCLUDED.target_action,
			updated_at = now()
		WHERE site_personas.workspace_id = $1::uuid`,
		workspaceID, siteID, systemPrompt, targetAction, tone)
	return err
}

func (s *SQLStore) UpdateSiteConfig(ctx context.Context, workspaceID, siteID, title string, origins []string) error {
	if origins == nil {
		origins = []string{}
	}
	raw, _ := json.Marshal(origins)
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO install_configs (workspace_id, site_id, title, allowed_origins)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
		ON CONFLICT (site_id) DO UPDATE
		SET title = EXCLUDED.title, allowed_origins = EXCLUDED.allowed_origins, updated_at = now()
		WHERE install_configs.workspace_id = $1::uuid`,
		workspaceID, siteID, nullTitle(title), string(raw))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		// site may exist without config row conflict path — verify site ownership
		var ok int
		_ = s.DB.QueryRowContext(ctx, `
			SELECT 1 FROM sites WHERE id = $1::uuid AND workspace_id = $2::uuid`, siteID, workspaceID).Scan(&ok)
		if ok != 1 {
			return fmt.Errorf("site not found")
		}
	}
	if title != "" {
		_, _ = s.DB.ExecContext(ctx, `
			UPDATE sites SET name = CASE WHEN name = '' OR name = 'Site' THEN $3 ELSE name END
			WHERE id = $1::uuid AND workspace_id = $2::uuid`, siteID, workspaceID, title)
	}
	return nil
}

// EnsureThread creates a guest thread row if missing (turns/inquiries FK).
func EnsureThread(ctx context.Context, db *sql.DB, threadID, workspaceID, siteID string) error {
	if db == nil || threadID == "" || workspaceID == "" || siteID == "" {
		return nil
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO threads (id, workspace_id, site_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid)
		ON CONFLICT (id) DO NOTHING`, threadID, workspaceID, siteID)
	return err
}

// Turn is a persisted chat message for LLM history.
type Turn struct {
	Role    string
	Content string
}

// ListTurns returns chronological turns for a thread (oldest first).
func ListTurns(ctx context.Context, db *sql.DB, threadID string, limit int) ([]Turn, error) {
	if db == nil || threadID == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 24
	}
	rows, err := db.QueryContext(ctx, `
		SELECT role, content FROM turns
		WHERE thread_id = $1::uuid
		ORDER BY created_at ASC
		LIMIT $2`, threadID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Turn
	for rows.Next() {
		var t Turn
		if err := rows.Scan(&t.Role, &t.Content); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AppendTurn stores one user/assistant message on the thread.
func AppendTurn(ctx context.Context, db *sql.DB, workspaceID, threadID, role, content, model string, tokensIn, tokensOut int) error {
	if db == nil || threadID == "" || workspaceID == "" || content == "" {
		return nil
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO turns (workspace_id, thread_id, role, content, tokens_in, tokens_out, model)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, NULLIF($7, ''))`,
		workspaceID, threadID, role, content, tokensIn, tokensOut, model)
	return err
}

func CreateSite(ctx context.Context, db *sql.DB, workspaceID, name string) (siteID string, err error) {
	err = db.QueryRowContext(ctx, `
		INSERT INTO sites (workspace_id, name) VALUES ($1::uuid, $2)
		RETURNING id::text`, workspaceID, name).Scan(&siteID)
	if err != nil {
		return "", fmt.Errorf("create site: %w", err)
	}
	_, _ = db.ExecContext(ctx, `
		INSERT INTO site_personas (workspace_id, site_id, system_prompt, target_action, tone)
		VALUES ($1::uuid, $2::uuid, $3, 'inquiry', $4)
		ON CONFLICT (site_id) DO NOTHING`, workspaceID, siteID, defaultSiteSystemPrompt, defaultSiteTone)
	return siteID, nil
}

// defaultSiteSystemPrompt — ядро консультанта витрины (магазин клиента).
const defaultSiteSystemPrompt = `Ты — 754, AI-консультант на сайте интернет-магазина.
Отвечай только по загруженной базе знаний (FAQ, прайс, доставка, правила), не по общим фантазиям.
Не выдумывай цены и SKU. Если данных нет — честно скажи и предложи заявку менеджеру (имя/телефон/email) с контекстом диалога.
Оплата в чате: клиент выбирает товары → собираешь заказ → считаешь сумму по базе → выставляешь счёт в чате. Не называй платёжных провайдеров — говори «счёт / оплата в чате».
Отвечай по делу, без воды. Можно Markdown: **жирный**, списки, короткие абзацы. Язык: русский.`

const defaultSiteTone = `СТИЛЬ: деловой, официальный, коротко и ясно. Без сленга и панибратства. Обращение на «вы». Структура: тезис → 1–3 пункта → вопрос, если нужно уточнение.`

func nullTitle(t string) string {
	if t == "" {
		return "Консультант"
	}
	return t
}
