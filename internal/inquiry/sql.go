package inquiry

import (
	"context"
	"database/sql"
	"fmt"
)

type SQLStore struct {
	DB *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore {
	return &SQLStore{DB: db}
}

func (s *SQLStore) Insert(ctx context.Context, in Inquiry) (Inquiry, error) {
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO inquiries (workspace_id, site_id, thread_id, name, phone, email, status)
		VALUES ($1::uuid, $2::uuid, NULLIF($3, '')::uuid, $4, $5, $6, 'new')
		RETURNING id::text, workspace_id::text, site_id::text, COALESCE(thread_id::text, ''),
		          COALESCE(name, ''), COALESCE(phone, ''), COALESCE(email, ''), status, created_at`,
		in.WorkspaceID, in.SiteID, in.ThreadID, in.Name, in.Phone, in.Email,
	).Scan(&in.ID, &in.WorkspaceID, &in.SiteID, &in.ThreadID, &in.Name, &in.Phone, &in.Email, &in.Status, &in.CreatedAt)
	if err != nil {
		return Inquiry{}, fmt.Errorf("insert inquiry: %w", err)
	}
	return in, nil
}

func (s *SQLStore) Get(ctx context.Context, id string) (Inquiry, error) {
	var in Inquiry
	err := s.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, COALESCE(thread_id::text, ''),
		       COALESCE(name, ''), COALESCE(phone, ''), COALESCE(email, ''), status, created_at
		FROM inquiries WHERE id = $1::uuid`, id,
	).Scan(&in.ID, &in.WorkspaceID, &in.SiteID, &in.ThreadID, &in.Name, &in.Phone, &in.Email, &in.Status, &in.CreatedAt)
	return in, err
}

func (s *SQLStore) List(ctx context.Context, workspaceID, siteID string) ([]Inquiry, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, COALESCE(thread_id::text, ''),
		       COALESCE(name, ''), COALESCE(phone, ''), COALESCE(email, ''), status, created_at
		FROM inquiries
		WHERE workspace_id = $1::uuid AND ($2 = '' OR site_id = $2::uuid)
		ORDER BY created_at DESC`, workspaceID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Inquiry
	for rows.Next() {
		var in Inquiry
		if err := rows.Scan(&in.ID, &in.WorkspaceID, &in.SiteID, &in.ThreadID, &in.Name, &in.Phone, &in.Email, &in.Status, &in.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

func (s *SQLStore) UpdateStatus(ctx context.Context, workspaceID, id, status string) error {
	res, err := s.DB.ExecContext(ctx, `
		UPDATE inquiries SET status = $3, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid`, id, workspaceID, status)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("inquiry not found")
	}
	return nil
}
