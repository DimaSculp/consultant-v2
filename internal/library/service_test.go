package library

import (
	"context"
	"strings"
	"testing"
)

func TestIngestAndSearch(t *testing.T) {
	svc := &Service{
		Repo:      NewMemoryRepository(),
		Embedder:  HashEmbedder{},
		ChunkSize: 40,
		Overlap:   5,
	}
	ctx := context.Background()
	doc, err := svc.IngestText(ctx, IngestFileInput{
		WorkspaceID: "ws1",
		SiteID:      "site1",
		Title:       "prices",
		Content:     strings.Repeat("Room rate is 5000 rubles per night. ", 10),
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Status != "ready" {
		t.Fatalf("status=%s", doc.Status)
	}
	passages, err := svc.Search(ctx, "ws1", "site1", "room rate rubles", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(passages) == 0 {
		t.Fatal("expected passages")
	}
	// Isolation: other workspace sees nothing.
	other, err := svc.Search(ctx, "ws2", "site1", "room rate rubles", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("leaked passages: %d", len(other))
	}
}

func TestChunkText(t *testing.T) {
	chunks := ChunkText(strings.Repeat("abcdefghij", 20), 50, 10)
	if len(chunks) < 2 {
		t.Fatalf("chunks=%d", len(chunks))
	}
}
