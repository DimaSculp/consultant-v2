package library

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Enqueuer interface {
	EnqueueIndexDocument(ctx context.Context, documentID string) error
}

type Service struct {
	Repo      Repository
	Embedder  Embedder
	HTTP      *http.Client
	Queue     Enqueuer
	ChunkSize int
	Overlap   int
}

func (s *Service) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

type IngestFileInput struct {
	WorkspaceID string
	SiteID      string
	Title       string
	Content     string
}

func (s *Service) IngestText(ctx context.Context, in IngestFileInput) (Document, error) {
	if in.WorkspaceID == "" || in.SiteID == "" || strings.TrimSpace(in.Content) == "" {
		return Document{}, fmt.Errorf("library: missing ingest fields")
	}
	doc, err := s.Repo.CreateDocument(ctx, Document{
		WorkspaceID: in.WorkspaceID,
		SiteID:      in.SiteID,
		Kind:        "text",
		Title:       fallback(in.Title, "document"),
		Status:      "pending",
		BodyText:    in.Content,
	})
	if err != nil {
		return Document{}, err
	}
	if s.Queue != nil {
		if err := s.Queue.EnqueueIndexDocument(ctx, doc.ID); err != nil {
			_ = s.Repo.UpdateDocumentStatus(ctx, doc.ID, "error", err.Error())
			return doc, fmt.Errorf("enqueue index: %w", err)
		}
		return doc, nil
	}
	if err := s.IndexDocument(ctx, doc.ID); err != nil {
		return doc, err
	}
	doc.Status = "ready"
	return doc, nil
}

func (s *Service) IngestURL(ctx context.Context, workspaceID, siteID, rawURL string) (Document, error) {
	doc, err := s.Repo.CreateDocument(ctx, Document{
		WorkspaceID: workspaceID,
		SiteID:      siteID,
		Kind:        "url",
		Title:       rawURL,
		SourceURI:   rawURL,
		Status:      "pending",
	})
	if err != nil {
		return Document{}, err
	}
	if s.Queue != nil {
		if err := s.Queue.EnqueueIndexDocument(ctx, doc.ID); err != nil {
			_ = s.Repo.UpdateDocumentStatus(ctx, doc.ID, "error", err.Error())
			return doc, err
		}
		return doc, nil
	}
	if err := s.IndexDocument(ctx, doc.ID); err != nil {
		return doc, err
	}
	doc.Status = "ready"
	return doc, nil
}

// IndexDocument loads a pending document and writes passages (used by worker).
func (s *Service) IndexDocument(ctx context.Context, documentID string) error {
	doc, err := s.Repo.GetDocument(ctx, documentID)
	if err != nil {
		return err
	}
	content := doc.BodyText
	if content == "" && doc.SourceURI != "" {
		content, err = s.fetchURL(ctx, doc.SourceURI)
		if err != nil {
			_ = s.Repo.UpdateDocumentStatus(ctx, doc.ID, "error", err.Error())
			return err
		}
	}
	if err := s.indexContent(ctx, doc, content); err != nil {
		_ = s.Repo.UpdateDocumentStatus(ctx, doc.ID, "error", err.Error())
		return err
	}
	return s.Repo.UpdateDocumentStatus(ctx, doc.ID, "ready", "")
}

func (s *Service) fetchURL(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch url: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch url status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (s *Service) indexContent(ctx context.Context, doc Document, content string) error {
	chunks := ChunkText(content, s.ChunkSize, s.Overlap)
	if len(chunks) == 0 {
		return fmt.Errorf("no chunks")
	}
	vectors, err := s.Embedder.Embed(ctx, chunks)
	if err != nil {
		return fmt.Errorf("embed: %w", err)
	}
	if len(vectors) != len(chunks) {
		return fmt.Errorf("embed count mismatch")
	}
	passages := make([]Passage, 0, len(chunks))
	for i, c := range chunks {
		passages = append(passages, Passage{
			WorkspaceID: doc.WorkspaceID,
			SiteID:      doc.SiteID,
			DocumentID:  doc.ID,
			Content:     c,
			TokenCount:  approxTokens(c),
			Embedding:   vectors[i],
		})
	}
	return s.Repo.ReplacePassages(ctx, doc.ID, passages)
}

func (s *Service) Search(ctx context.Context, workspaceID, siteID, query string, topK int) ([]Passage, error) {
	if topK <= 0 {
		topK = 6
	}
	vecs, err := s.Embedder.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 {
		return nil, fmt.Errorf("empty embedding")
	}
	return s.Repo.SearchPassages(ctx, workspaceID, siteID, vecs[0], topK)
}

func (s *Service) ListDocuments(ctx context.Context, workspaceID, siteID string) ([]Document, error) {
	if s.Repo == nil {
		return nil, fmt.Errorf("library: no repository")
	}
	return s.Repo.ListDocuments(ctx, workspaceID, siteID)
}

func (s *Service) DeleteDocument(ctx context.Context, workspaceID, siteID, documentID string) error {
	if s.Repo == nil {
		return fmt.Errorf("library: no repository")
	}
	return s.Repo.DeleteDocument(ctx, workspaceID, siteID, documentID)
}

func (s *Service) ContextBlock(ctx context.Context, workspaceID, siteID, query string) (string, error) {
	passages, err := s.Search(ctx, workspaceID, siteID, query, 6)
	if err != nil {
		return "", err
	}
	if len(passages) == 0 {
		return "", nil
	}
	var b strings.Builder
	for i, p := range passages {
		fmt.Fprintf(&b, "[%d] %s\n", i+1, p.Content)
	}
	return b.String(), nil
}

func fallback(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
