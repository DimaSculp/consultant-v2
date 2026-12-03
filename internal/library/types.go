package library

import (
	"context"
	"time"
)

type Document struct {
	ID          string
	WorkspaceID string
	SiteID      string
	Kind        string
	Title       string
	SourceURI   string
	Status      string
	ErrorText   string
	BodyText    string
	CreatedAt   time.Time
}

type Passage struct {
	ID          string
	WorkspaceID string
	SiteID      string
	DocumentID  string
	Content     string
	TokenCount  int
	Embedding   []float32
}

type Embedder interface {
	Embed(ctx context.Context, inputs []string) ([][]float32, error)
}

type Repository interface {
	CreateDocument(ctx context.Context, d Document) (Document, error)
	GetDocument(ctx context.Context, id string) (Document, error)
	UpdateDocumentStatus(ctx context.Context, id, status, errText string) error
	ListDocuments(ctx context.Context, workspaceID, siteID string) ([]Document, error)
	DeleteDocument(ctx context.Context, workspaceID, siteID, documentID string) error
	ReplacePassages(ctx context.Context, documentID string, passages []Passage) error
	SearchPassages(ctx context.Context, workspaceID, siteID string, query []float32, topK int) ([]Passage, error)
}
