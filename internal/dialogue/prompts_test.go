package dialogue

import (
	"strings"
	"testing"
)

func TestNormalizeStyle(t *testing.T) {
	if NormalizeStyle("") != "formal" || NormalizeStyle("STREET") != "street" || NormalizeStyle("formal") != "formal" {
		t.Fatal("normalize style failed")
	}
}

func TestPersonaForStyleSharesCore(t *testing.T) {
	f := PersonaForStyle("formal")
	s := PersonaForStyle("street")
	if f.SystemPrompt != ProductCore || s.SystemPrompt != ProductCore {
		t.Fatal("both personas must share ProductCore")
	}
	if !strings.Contains(f.Tone, "деловой") {
		t.Fatalf("formal tone missing: %q", f.Tone)
	}
	if !strings.Contains(s.Tone, "втыкаешь виджет") {
		t.Fatalf("street tone missing: %q", s.Tone)
	}
	joined := strings.Join(f.Forbidden, " ")
	if !strings.Contains(joined, "платёжные провайдеры") && !strings.Contains(joined, "ЮKassa") {
		t.Fatal("expected forbidden rule about payment providers")
	}
}

func TestWelcomeAndChipsByStyle(t *testing.T) {
	if !strings.Contains(WelcomeForStyle("formal"), "AI-консультант") {
		t.Fatal("formal welcome")
	}
	if !strings.Contains(WelcomeForStyle("street"), "втыкаешь") {
		t.Fatal("street welcome")
	}
	if len(StarterChipsForStyle("street")) != 5 {
		t.Fatal("street chips")
	}
}

func TestBuildMessagesInjectsStyleTone(t *testing.T) {
	svc := &Service{}
	msgs := svc.buildMessages(PersonaForStyle("street"), nil, "Как подключить?", "Виджет + install key ~5 минут.")
	sys := msgs[0].Content
	if !strings.Contains(sys, ProductCore[:50]) {
		t.Fatalf("missing core: %q", sys)
	}
	if !strings.Contains(sys, ToneStreet[:40]) {
		t.Fatalf("missing street tone: %q", sys)
	}
	if !strings.Contains(sys, "Markdown") {
		t.Fatalf("markdown not allowed in guardrail: %q", sys)
	}
}
