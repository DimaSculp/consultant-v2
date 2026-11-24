package dialogue

import (
	"context"
	"fmt"
	"strings"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
)

type ChatLLM interface {
	Chat(ctx context.Context, messages []llm.ChatMessage) (llm.ChatResult, error)
}

type Persona struct {
	SystemPrompt string
	TargetAction string
	Tone         string
}

type Thread struct {
	ID          string
	WorkspaceID string
	SiteID      string
	IsTest      bool
}

type Turn struct {
	Role    string
	Content string
}

type Reply struct {
	Content   string
	OfferLead bool
	Model     string
	TokensIn  int
	TokensOut int
}

type Service struct {
	Library   *library.Service
	LLM       ChatLLM
	Allowance *allowance.Service
	Guardrail string
}

func (s *Service) Reply(ctx context.Context, thread Thread, persona Persona, history []Turn, userText string) (Reply, error) {
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return Reply{}, fmt.Errorf("пустое сообщение")
	}
	persona = withDefaults(persona)
	if s.Allowance != nil && !s.Allowance.CanReply(thread.WorkspaceID) {
		text := "Спасибо за интерес! Оставьте, пожалуйста, контакт — менеджер свяжется и всё подберёт."
		return Reply{Content: text, OfferLead: true}, nil
	}
	contextBlock, err := s.Library.ContextBlock(ctx, thread.WorkspaceID, thread.SiteID, userText)
	if err != nil {
		return Reply{}, err
	}
	if strings.TrimSpace(contextBlock) == "" {
		text := "По этому вопросу точных данных в базе нет. Могу уточнить у менеджера — оставьте контакт."
		return Reply{Content: text, OfferLead: true}, nil
	}
	msgs := s.buildMessages(persona, history, userText, contextBlock)
	res, err := s.LLM.Chat(ctx, msgs)
	if err != nil {
		return Reply{}, err
	}
	if s.Allowance != nil {
		s.Allowance.RecordReply(ctx, thread.WorkspaceID, thread.SiteID, res.Model, res.TokensIn, res.TokensOut)
	}
	return Reply{
		Content:   res.Content,
		OfferLead: shouldOfferLead(persona, history, userText),
		Model:     res.Model,
		TokensIn:  res.TokensIn,
		TokensOut: res.TokensOut,
	}, nil
}

func (s *Service) buildMessages(persona Persona, history []Turn, userText, contextBlock string) []llm.ChatMessage {
	persona = withDefaults(persona)
	guard := s.Guardrail
	if strings.TrimSpace(guard) == "" {
		guard = DefaultGuardrail
	}
	system := strings.TrimSpace(persona.SystemPrompt + "\n\n" + guard + "\n\nБаза знаний:\n" + contextBlock)
	msgs := []llm.ChatMessage{{Role: "system", Content: system}}
	start := 0
	if len(history) > 12 {
		start = len(history) - 12
	}
	for _, t := range history[start:] {
		msgs = append(msgs, llm.ChatMessage{Role: t.Role, Content: t.Content})
	}
	msgs = append(msgs, llm.ChatMessage{Role: "user", Content: userText})
	return msgs
}

func shouldOfferLead(persona Persona, history []Turn, userText string) bool {
	if persona.TargetAction != "" && persona.TargetAction != "inquiry" && persona.TargetAction != "lead" {
		return false
	}
	userTurns := 0
	for _, t := range history {
		if t.Role == "user" {
			userTurns++
		}
	}
	if userTurns >= 1 {
		return true
	}
	low := strings.ToLower(userText)
	for _, k := range []string{
		"цен", "стоим", "скольк", "прайс", "руб",
		"заказ", "купит", "оплат", "доставк", "налич",
		"запис", "хочу", "нужно", "можно ли",
		"price", "cost", "buy", "order",
	} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}
