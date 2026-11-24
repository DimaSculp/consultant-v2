package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type SQLRepository struct {
	DB *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{DB: db}
}

func (r *SQLRepository) CreateWorkspace(ctx context.Context, name, locale string) (Workspace, error) {
	var ws Workspace
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO workspaces (name, locale) VALUES ($1, $2)
		RETURNING id::text, name, locale, created_at`, name, locale,
	).Scan(&ws.ID, &ws.Name, &ws.Locale, &ws.CreatedAt)
	if err != nil {
		return Workspace{}, fmt.Errorf("create workspace: %w", err)
	}
	return ws, nil
}

func (r *SQLRepository) CreateMember(ctx context.Context, m Member) (Member, error) {
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO members (workspace_id, email, password_hash, role, is_studio_admin)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, workspace_id::text, email, password_hash, role, is_studio_admin, created_at`,
		m.WorkspaceID, m.Email, m.PasswordHash, nullIfEmpty(m.Role, "owner"), m.IsStudioAdmin,
	).Scan(&m.ID, &m.WorkspaceID, &m.Email, &m.PasswordHash, &m.Role, &m.IsStudioAdmin, &m.CreatedAt)
	if err != nil {
		return Member{}, fmt.Errorf("create member: %w", err)
	}
	return m, nil
}

func (r *SQLRepository) FindMemberByEmail(ctx context.Context, email string) (Member, error) {
	var m Member
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, email, password_hash, role, is_studio_admin, created_at
		FROM members WHERE email = $1`, email,
	).Scan(&m.ID, &m.WorkspaceID, &m.Email, &m.PasswordHash, &m.Role, &m.IsStudioAdmin, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, errNotFound
	}
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

func (r *SQLRepository) FindMemberByID(ctx context.Context, id string) (Member, error) {
	var m Member
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, email, password_hash, role, is_studio_admin, created_at
		FROM members WHERE id = $1::uuid`, id,
	).Scan(&m.ID, &m.WorkspaceID, &m.Email, &m.PasswordHash, &m.Role, &m.IsStudioAdmin, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, errNotFound
	}
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

func (r *SQLRepository) CreateSession(ctx context.Context, s Session) (Session, error) {
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO member_sessions (member_id, workspace_id, token_hash, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING id::text, member_id::text, workspace_id::text, token_hash, expires_at, created_at`,
		s.MemberID, s.WorkspaceID, s.TokenHash, s.ExpiresAt,
	).Scan(&s.ID, &s.MemberID, &s.WorkspaceID, &s.TokenHash, &s.ExpiresAt, &s.CreatedAt)
	if err != nil {
		return Session{}, fmt.Errorf("create session: %w", err)
	}
	return s, nil
}

func (r *SQLRepository) FindSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error) {
	var s Session
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, member_id::text, workspace_id::text, token_hash, expires_at, created_at
		FROM member_sessions WHERE token_hash = $1`, tokenHash,
	).Scan(&s.ID, &s.MemberID, &s.WorkspaceID, &s.TokenHash, &s.ExpiresAt, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, errNotFound
	}
	if err != nil {
		return Session{}, err
	}
	return s, nil
}

func (r *SQLRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM member_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (r *SQLRepository) CreateResetToken(ctx context.Context, t ResetToken) error {
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO password_reset_tokens (token, member_id, expires_at)
		VALUES ($1, $2::uuid, $3)`, t.Token, t.MemberID, t.ExpiresAt)
	return err
}

func (r *SQLRepository) ConsumeResetToken(ctx context.Context, token string) (ResetToken, error) {
	var t ResetToken
	err := r.DB.QueryRowContext(ctx, `
		DELETE FROM password_reset_tokens
		WHERE token = $1
		RETURNING token, member_id::text, expires_at`, token,
	).Scan(&t.Token, &t.MemberID, &t.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ResetToken{}, errNotFound
	}
	return t, err
}

func (r *SQLRepository) UpdatePasswordHash(ctx context.Context, memberID, passwordHash string) error {
	res, err := r.DB.ExecContext(ctx, `
		UPDATE members SET password_hash = $2, updated_at = now() WHERE id = $1::uuid`, memberID, passwordHash)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errNotFound
	}
	return nil
}

func (r *SQLRepository) CreateEntitlement(ctx context.Context, e Entitlement) (Entitlement, error) {
	var tierID string
	if err := r.DB.QueryRowContext(ctx, `SELECT id::text FROM tiers WHERE code = $1`, e.TierCode).Scan(&tierID); err != nil {
		return Entitlement{}, fmt.Errorf("tier %q: %w", e.TierCode, err)
	}
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO entitlements (workspace_id, tier_id, status, trial_ends_at, current_period_end)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		RETURNING id::text, workspace_id::text, status, COALESCE(trial_ends_at, now()), COALESCE(current_period_end, now())`,
		e.WorkspaceID, tierID, nullIfEmpty(e.Status, "trial"), nullTime(e.TrialEndsAt), nullTime(e.CurrentPeriodEnd),
	).Scan(&e.ID, &e.WorkspaceID, &e.Status, &e.TrialEndsAt, &e.CurrentPeriodEnd)
	if err != nil {
		return Entitlement{}, fmt.Errorf("create entitlement: %w", err)
	}
	return e, nil
}

func (r *SQLRepository) GetEntitlement(ctx context.Context, workspaceID string) (Entitlement, error) {
	var e Entitlement
	err := r.DB.QueryRowContext(ctx, `
		SELECT e.id::text, e.workspace_id::text, t.code, e.status,
		       COALESCE(e.trial_ends_at, now()), COALESCE(e.current_period_end, now())
		FROM entitlements e
		JOIN tiers t ON t.id = e.tier_id
		WHERE e.workspace_id = $1::uuid`, workspaceID,
	).Scan(&e.ID, &e.WorkspaceID, &e.TierCode, &e.Status, &e.TrialEndsAt, &e.CurrentPeriodEnd)
	if errors.Is(err, sql.ErrNoRows) {
		return Entitlement{}, errNotFound
	}
	return e, err
}

func (r *SQLRepository) GetNotifyJSON(ctx context.Context, workspaceID string) (string, error) {
	var raw string
	err := r.DB.QueryRowContext(ctx, `SELECT notify::text FROM workspaces WHERE id = $1::uuid`, workspaceID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "{}", errNotFound
	}
	return raw, err
}

func (r *SQLRepository) SetNotifyJSON(ctx context.Context, workspaceID, raw string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE workspaces SET notify = $2::jsonb, updated_at = now() WHERE id = $1::uuid`, workspaceID, raw)
	return err
}

func nullIfEmpty(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
