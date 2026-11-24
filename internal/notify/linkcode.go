package notify

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type LinkCodeStore struct {
	DB *sql.DB
}

func (s *LinkCodeStore) Create(ctx context.Context, workspaceID, channel string, ttl time.Duration) (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := strings.ToUpper(hex.EncodeToString(b))
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO notify_link_codes (workspace_id, channel, code, expires_at)
		VALUES ($1::uuid, $2, $3, $4)`, workspaceID, channel, code, time.Now().UTC().Add(ttl))
	return code, err
}

func (s *LinkCodeStore) Consume(ctx context.Context, code, channel string) (workspaceID string, err error) {
	err = s.DB.QueryRowContext(ctx, `
		UPDATE notify_link_codes
		SET consumed_at = now()
		WHERE code = $1 AND channel = $2 AND consumed_at IS NULL AND expires_at > now()
		RETURNING workspace_id::text`, code, channel).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("invalid or expired code")
	}
	return workspaceID, err
}

func BindChatID(ctx context.Context, db *sql.DB, workspaceID, field, chatID string) error {
	var raw string
	if err := db.QueryRowContext(ctx, `SELECT notify::text FROM workspaces WHERE id = $1::uuid`, workspaceID).Scan(&raw); err != nil {
		return err
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(raw), &m)
	if m == nil {
		m = map[string]any{}
	}
	m[field] = chatID
	b, _ := json.Marshal(m)
	_, err := db.ExecContext(ctx, `UPDATE workspaces SET notify = $2::jsonb, updated_at = now() WHERE id = $1::uuid`, workspaceID, string(b))
	return err
}
