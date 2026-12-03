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
	ctx := context.Background()
	lib := &library.Service{Repo: library.NewMemoryRepository(), Embedder: library.HashEmbedder{}, ChunkSize: 80, Overlap: 10}
	_, err := lib.IngestText(ctx, library.IngestFileInput{
		WorkspaceID: "ws", SiteID: "site", Title: "faq",
		Content: "Завтрак включён с 8 до 10. Трансфер стоит 2000 рублей.",
	})
	if err != nil {
		t.Fatal(err)
	}
	allow := &allowance.Service{}
	allow.SetLimit("ws", 1)
	svc := &Service{Library: lib, LLM: llm.FakeChat{Reply: "Завтрак включён с 8 до 10."}, Allowance: allow}

	r1, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "site"}, Persona{TargetAction: "inquiry"}, nil, "Когда завтрак?")
	if err != nil || r1.Content == "" {
		t.Fatalf("r1=%+v err=%v", r1, err)
	}

	r2, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "site"}, Persona{TargetAction: "inquiry"}, nil, "Ещё раз?")
	if err != nil {
		t.Fatal(err)
	}
	if !r2.OfferLead {
		t.Fatal("expected lead offer when quota exhausted")
	}

	empty, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "other"}, Persona{}, nil, "Неизвестная тема xyz")
	if err != nil {
		t.Fatal(err)
	}
	if !empty.OfferLead {
		t.Fatal("expected contact offer without context")
	}
}

func TestBuildMessagesRussianDefaults(t *testing.T) {
	svc := &Service{}
	msgs := svc.buildMessages(Persona{}, nil, "Сколько стоит?", "Цена 1000 рублей.")
	if len(msgs) < 2 {
		t.Fatalf("msgs=%d", len(msgs))
	}
	sys := msgs[0].Content
	if !strings.Contains(sys, "База знаний:") {
		t.Fatalf("missing russian context label: %q", sys)
	}
	if !strings.Contains(sys, "ТОЛЬКО на русском") {
		t.Fatalf("missing russian guardrail: %q", sys)
	}
	if !strings.Contains(sys, ProductCore[:40]) {
		t.Fatalf("missing product core: %q", sys)
	}
	if !strings.Contains(sys, "Markdown") {
		t.Fatalf("missing markdown allowance: %q", sys)
	}
	if strings.Contains(sys, "Answer ONLY") || strings.Contains(sys, "Context:") {
		t.Fatalf("english prompt leaked: %q", sys)
	}
}

func TestBuildMessagesIncludesHistory(t *testing.T) {
	svc := &Service{}
	history := []Turn{
		{Role: "user", Content: "Не понимаю зачем консультант магазину"},
		{Role: "assistant", Content: "Хотите узнать про тарифы или установку?"},
	}
	msgs := svc.buildMessages(Persona{}, history, "да", "Тарифы: Старт 3500.")
	if len(msgs) != 4 {
		t.Fatalf("expected system+2 history+user, got %d", len(msgs))
	}
	if msgs[1].Role != "user" || msgs[2].Role != "assistant" || msgs[3].Content != "да" {
		t.Fatalf("history order broken: %+v", msgs)
	}
}

func TestRetrievalQueryUsesPriorUserMessage(t *testing.T) {
	history := []Turn{
		{Role: "user", Content: "Сколько стоит консультант для магазина?"},
		{Role: "assistant", Content: "Хотите узнать про тарифы?"},
	}
	q := retrievalQuery("да", history)
	if q != "Сколько стоит консультант для магазина?" {
		t.Fatalf("rag query=%q", q)
	}
	if !isShortAffirmation("да") || isShortAffirmation("Сколько стоит?") {
		t.Fatal("short affirmation detection failed")
	}
}

func TestReplyKeepsGoingWithHistoryWhenRAGMisses(t *testing.T) {
	ctx := context.Background()
	lib := &library.Service{Repo: library.NewMemoryRepository(), Embedder: library.HashEmbedder{}, ChunkSize: 80, Overlap: 10}
	_, _ = lib.IngestText(ctx, library.IngestFileInput{
		WorkspaceID: "ws", SiteID: "site", Title: "faq",
		Content: "Тариф Старт 3500 рублей в месяц. Тариф Бизнес 5000 рублей.",
	})
	svc := &Service{Library: lib, LLM: llm.FakeChat{Reply: "Отлично, расскажу про тарифы."}}
	history := []Turn{
		{Role: "user", Content: "Зачем консультант строительному магазину?"},
		{Role: "assistant", Content: "Хотите узнать больше про тарифы или установку?"},
	}
	reply, err := svc.Reply(ctx, Thread{WorkspaceID: "ws", SiteID: "site"}, Persona{}, history, "да")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content == "" {
		t.Fatal("expected LLM reply with history even for short yes")
	}
	if strings.Contains(reply.Content, "точных данных в базе нет") {
		t.Fatalf("should not short-circuit empty KB when history exists: %q", reply.Content)
	}
}
