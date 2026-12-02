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
		VALUES ($1::uuid, $2::uuid, $3, 'inquiry', 'friendly')
		ON CONFLICT (site_id) DO NOTHING`, workspaceID, siteID, defaultSiteSystemPrompt)
	return siteID, nil
}

// defaultSiteSystemPrompt совпадает по смыслу с dialogue.DefaultSystemPrompt.
const defaultSiteSystemPrompt = `Ты — вежливый онлайн-консультант магазина или сайта на русском языке.
Отвечай кратко, по делу и только на русском.
Не выдумывай факты: опирайся на переданную базу знаний.
Если данных недостаточно — честно скажи об этом и предложи оставить контакты, чтобы менеджер связался.
Не говори, что ты искусственный интеллект, если тебя об этом прямо не спросили.
Тон: дружелюбный, уверенный, без канцелярита.`

func nullTitle(t string) string {
	if t == "" {
		return "Консультант"
	}
	return t
}
