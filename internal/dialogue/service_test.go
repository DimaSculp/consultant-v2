package dialogue

import (
	"context"
	"strings"
	"testing"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
)

func TestReplyGroundedAndQuota(t *testing.T) {
	lib := &library.Service{Repo: library.NewMemoryRepository(), Embedder: library.HashEmbedder{}, ChunkSize: 80, Overlap: 10}
	ctx := context.Background()
	_, err := lib.IngestText(ctx, library.IngestFileInput{
		WorkspaceID: "ws", SiteID: "site", Title: "faq",
		Content: "Breakfast is included from 8 to 10. Transfer costs 2000 rubles.",
	})
	if err != nil {
		t.Fatal(err)
	}
	allow := &allowance.Service{}
	allow.SetLimit("ws", 1)
	svc := &Service{Library: lib, LLM: llm.FakeChat{Reply: "Breakfast is included 8-10."}, Allowance: allow}

	r1, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "site"}, Persona{TargetAction: "inquiry"}, nil, "When is breakfast?")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r1.Content, "Breakfast") {
		t.Fatalf("reply=%q", r1.Content)
	}
	r2, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "site"}, Persona{TargetAction: "inquiry"}, nil, "Again?")
	if err != nil {
		t.Fatal(err)
	}
	if !r2.OfferLead {
		t.Fatal("expected lead offer when quota exhausted")
	}

	empty, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "other"}, Persona{}, nil, "Unknown topic xyz")
	if err != nil {
		t.Fatal(err)
	}
	if !empty.OfferLead {
		t.Fatal("expected contact offer without context")
	}
}
