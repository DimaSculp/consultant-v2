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
	SystemPrompt  string
	TargetAction  string
	Tone          string
	Fallback      string
	Forbidden     []string
	AssistantName string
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

// AgentCard — карточка для виджета (совместима с 754studio-web AgentCard).
type AgentCard struct {
	Type          string         `json:"type"`
	Title         string         `json:"title,omitempty"`
	Amount        string         `json:"amount,omitempty"`
	URL           string         `json:"url,omitempty"`
	Label         string         `json:"label,omitempty"`
	Description   string         `json:"description,omitempty"`
	ConfirmLabel  string         `json:"confirm_label,omitempty"`
	CancelLabel   string         `json:"cancel_label,omitempty"`
	Items         []any          `json:"items,omitempty"`
	Total         string         `json:"total,omitempty"`
	ChipItems     []string       `json:"-"`
}

type Reply struct {
	Content   string
	OfferLead bool
	Model     string
	TokensIn  int
	TokensOut int
	Cards     []AgentCard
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
	ragQuery := retrievalQuery(userText, history)
	contextBlock, err := s.Library.ContextBlock(ctx, thread.WorkspaceID, thread.SiteID, ragQuery)
	if err != nil {
		return Reply{}, err
	}
	if strings.TrimSpace(contextBlock) == "" && len(history) == 0 {
		text := "По этому вопросу точных данных в базе нет. Могу уточнить у менеджера — оставьте контакт в Telegram или телефон."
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
	reply := Reply{
		Content:   res.Content,
		OfferLead: shouldOfferLead(persona, history, userText),
		Model:     res.Model,
		TokensIn:  res.TokensIn,
		TokensOut: res.TokensOut,
	}
	if card, ok := MockPaymentCardForMessage(userText); ok {
		reply.Cards = []AgentCard{card}
		reply.OfferLead = true
	}
	return reply, nil
}

func (s *Service) buildMessages(persona Persona, history []Turn, userText, contextBlock string) []llm.ChatMessage {
	persona = withDefaults(persona)
	guard := s.Guardrail
	if strings.TrimSpace(guard) == "" {
		guard = DefaultGuardrail
	}
	var b strings.Builder
	b.WriteString(persona.SystemPrompt)
	b.WriteString("\n\n")
	b.WriteString(DefaultGoal)
	b.WriteString("\nТон: ")
	b.WriteString(persona.Tone)
	if len(persona.Forbidden) > 0 {
		b.WriteString("\nЗапрещено: ")
		b.WriteString(strings.Join(persona.Forbidden, "; "))
		b.WriteByte('.')
	}
	if persona.Fallback != "" {
		b.WriteString("\nЕсли нет ответа в базе: ")
		b.WriteString(persona.Fallback)
	}
	b.WriteString("\n\n")
	b.WriteString(guard)
	if strings.TrimSpace(contextBlock) != "" {
		b.WriteString("\n\nБаза знаний:\n")
		b.WriteString(contextBlock)
	} else {
		b.WriteString("\n\nБаза знаний: (для этой реплики точных фрагментов нет — опирайся на историю диалога и не начинай разговор заново).")
	}

	msgs := []llm.ChatMessage{{Role: "system", Content: strings.TrimSpace(b.String())}}
	start := 0
	if len(history) > 12 {
		start = len(history) - 12
	}
	for _, t := range history[start:] {
		role := t.Role
		if role != "user" && role != "assistant" && role != "system" {
			role = "assistant"
		}
		msgs = append(msgs, llm.ChatMessage{Role: role, Content: t.Content})
	}
	msgs = append(msgs, llm.ChatMessage{Role: "user", Content: userText})
	return msgs
}

// retrievalQuery picks a better FAQ search string for short affirmations like «да».
func retrievalQuery(userText string, history []Turn) string {
	if !isShortAffirmation(userText) {
		return userText
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && !isShortAffirmation(history[i].Content) {
			return history[i].Content
		}
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "assistant" && strings.TrimSpace(history[i].Content) != "" {
			return history[i].Content
		}
	}
	return userText
}

func isShortAffirmation(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	low = strings.Trim(low, ".!,?…")
	switch low {
	case "да", "давай", "хорошо", "ок", "окей", "ага", "угу", "хочу", "конечно",
		"yes", "ok", "okay", "sure", "yep", "+":
		return true
	}
	return len([]rune(low)) <= 3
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
		"цен", "стоим", "скольк", "прайс", "руб", "тариф",
		"заказ", "купит", "оплат", "доставк", "налич",
		"запис", "хочу", "нужно", "можно ли", "подключ", "пробн",
		"price", "cost", "buy", "order",
	} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

// MockPaymentCardForMessage — демо-счёт в чате для Бизнес/Про (без живого провайдера).
func MockPaymentCardForMessage(userText string) (AgentCard, bool) {
	low := strings.ToLower(userText)
	wantsPay := strings.Contains(low, "оплат") || strings.Contains(low, "счёт") ||
		strings.Contains(low, "счет") || strings.Contains(low, "квитан") ||
		strings.Contains(low, "купить") || strings.Contains(low, "оформить")
	if !wantsPay {
		return AgentCard{}, false
	}
	// Старт — без карточки оплаты.
	if strings.Contains(low, "старт") && !strings.Contains(low, "бизнес") && !strings.Contains(low, "про") {
		return AgentCard{}, false
	}
	amount := "5 000 ₽"
	title := "Тариф «Бизнес» — 1 месяц"
	if strings.Contains(low, "про") || strings.Contains(low, "10000") || strings.Contains(low, "10 000") {
		amount = "10 000 ₽"
		title = "Тариф «Про» — 1 месяц"
	}
	return AgentCard{
		Type:   "payment_link",
		Title:  title,
		Amount: amount,
		URL:    "#mock-pay",
		Label:  "Оплатить (демо)",
	}, true
}
