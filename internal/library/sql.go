package library

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/pgvector/pgvector-go"
)

type SQLRepository struct {
	DB *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{DB: db}
}

func (r *SQLRepository) CreateDocument(ctx context.Context, d Document) (Document, error) {
	err := r.DB.QueryRowContext(ctx, `
		INSERT INTO library_documents (workspace_id, site_id, kind, title, source_uri, status, body_text)
		VALUES ($1::uuid, $2::uuid, $3, $4, NULLIF($5, ''), $6, $7)
		RETURNING id::text, workspace_id::text, site_id::text, kind, title, COALESCE(source_uri, ''), status, COALESCE(error_text, ''), body_text, created_at`,
		d.WorkspaceID, d.SiteID, d.Kind, d.Title, d.SourceURI, nullStatus(d.Status), d.BodyText,
	).Scan(&d.ID, &d.WorkspaceID, &d.SiteID, &d.Kind, &d.Title, &d.SourceURI, &d.Status, &d.ErrorText, &d.BodyText, &d.CreatedAt)
	if err != nil {
		return Document{}, fmt.Errorf("create document: %w", err)
	}
	return d, nil
}

func (r *SQLRepository) GetDocument(ctx context.Context, id string) (Document, error) {
	var d Document
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, kind, title, COALESCE(source_uri, ''),
		       status, COALESCE(error_text, ''), COALESCE(body_text, ''), created_at
		FROM library_documents WHERE id = $1::uuid`, id,
	).Scan(&d.ID, &d.WorkspaceID, &d.SiteID, &d.Kind, &d.Title, &d.SourceURI, &d.Status, &d.ErrorText, &d.BodyText, &d.CreatedAt)
	if err != nil {
		return Document{}, err
	}
	return d, nil
}

func (r *SQLRepository) UpdateDocumentStatus(ctx context.Context, id, status, errText string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE library_documents SET status = $2, error_text = NULLIF($3, ''), updated_at = now()
		WHERE id = $1::uuid`, id, status, errText)
	return err
}

func (r *SQLRepository) DeleteDocument(ctx context.Context, workspaceID, siteID, documentID string) error {
	res, err := r.DB.ExecContext(ctx, `
		DELETE FROM library_documents
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND site_id = $3::uuid`,
		documentID, workspaceID, siteID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("document not found")
	}
	return nil
}

func (r *SQLRepository) ListDocuments(ctx context.Context, workspaceID, siteID string) ([]Document, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, kind, title, COALESCE(source_uri, ''),
		       status, COALESCE(error_text, ''), COALESCE(body_text, ''), created_at
		FROM library_documents WHERE workspace_id = $1::uuid AND site_id = $2::uuid
		ORDER BY created_at DESC`, workspaceID, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Document
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.SiteID, &d.Kind, &d.Title, &d.SourceURI, &d.Status, &d.ErrorText, &d.BodyText, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *SQLRepository) ReplacePassages(ctx context.Context, documentID string, passages []Passage) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM library_passages WHERE document_id = $1::uuid`, documentID); err != nil {
		return err
	}
	for _, p := range passages {
		vec := pgvector.NewVector(p.Embedding)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO library_passages (workspace_id, site_id, document_id, content, token_count, embedding)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6)`,
			p.WorkspaceID, p.SiteID, documentID, p.Content, p.TokenCount, vec,
		); err != nil {
			return fmt.Errorf("insert passage: %w", err)
		}
	}
	return tx.Commit()
}

func (r *SQLRepository) SearchPassages(ctx context.Context, workspaceID, siteID string, query []float32, topK int) ([]Passage, error) {
	vec := pgvector.NewVector(query)
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, document_id::text, content, token_count
		FROM library_passages
		WHERE workspace_id = $1::uuid AND site_id = $2::uuid AND embedding IS NOT NULL
		ORDER BY embedding <=> $3
		LIMIT $4`, workspaceID, siteID, vec, topK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Passage
	for rows.Next() {
		var p Passage
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.SiteID, &p.DocumentID, &p.Content, &p.TokenCount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func nullStatus(s string) string {
	if strings.TrimSpace(s) == "" {
		return "pending"
	}
	return s
}
