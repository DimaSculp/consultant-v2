package dialogue

import (
	"context"
	"fmt"
	"strings"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/commerce"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
)

type ChatLLM interface {
	Chat(ctx context.Context, messages []llm.ChatMessage) (llm.ChatResult, error)
	ChatWithTools(ctx context.Context, messages []llm.ChatMessage, tools []llm.ToolDef) (llm.ChatResult, error)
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
	Type         string `json:"type"`
	Title        string `json:"title,omitempty"`
	Amount       string `json:"amount,omitempty"`
	URL          string `json:"url,omitempty"`
	Label        string `json:"label,omitempty"`
	Description  string `json:"description,omitempty"`
	ConfirmLabel string `json:"confirm_label,omitempty"`
	CancelLabel  string `json:"cancel_label,omitempty"`
	Items        []any  `json:"items,omitempty"`
	Total        string `json:"total,omitempty"`
	OrderID      string `json:"order_id,omitempty"`
	Status       string `json:"status,omitempty"`
	ChipItems    []string `json:"-"`
}

type Reply struct {
	Content     string
	OfferLead   bool
	Model       string
	TokensIn    int
	TokensOut   int
	Cards       []AgentCard
	AgentStatus string
}

type Service struct {
	Library   *library.Service
	LLM       ChatLLM
	Allowance *allowance.Service
	Commerce  *commerce.Service
	Guardrail string
}

const maxToolIters = 5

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
	contextBlock := ""
	if s.Library != nil {
		var err error
		contextBlock, err = s.Library.ContextBlock(ctx, thread.WorkspaceID, thread.SiteID, ragQuery)
		if err != nil {
			return Reply{}, err
		}
	}
	if strings.TrimSpace(contextBlock) == "" && len(history) == 0 && s.Commerce == nil {
		text := "По этому вопросу точных данных в базе нет. Могу уточнить у менеджера — оставьте контакт в Telegram или телефон."
		return Reply{Content: text, OfferLead: true}, nil
	}

	msgs := s.buildMessages(persona, history, userText, contextBlock)
	tools := commerceTools()
	if s.Commerce == nil {
		tools = nil
	}

	var (
		cards       []AgentCard
		lastStage   string
		totalIn     int
		totalOut    int
		model       string
		finalContent string
	)

	for iter := 0; iter < maxToolIters; iter++ {
		var res llm.ChatResult
		var err error
		if len(tools) > 0 {
			res, err = s.LLM.ChatWithTools(ctx, msgs, tools)
		} else {
			res, err = s.LLM.Chat(ctx, msgs)
		}
		if err != nil {
			return Reply{}, err
		}
		totalIn += res.TokensIn
		totalOut += res.TokensOut
		if res.Model != "" {
			model = res.Model
		}
		if len(res.ToolCalls) == 0 {
			finalContent = res.Content
			break
		}
		msgs = append(msgs, llm.ChatMessage{
			Role:      "assistant",
			Content:   res.Content,
			ToolCalls: res.ToolCalls,
		})
		for _, call := range res.ToolCalls {
			tr := s.runTool(ctx, thread, call)
			lastStage = tr.Stage
			mergeCards(&cards, tr.Cards)
			msgs = append(msgs, llm.ChatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Name:       call.Function.Name,
				Content:    tr.JSON,
			})
		}
		if iter == maxToolIters-1 {
			finalContent = res.Content
			if strings.TrimSpace(finalContent) == "" {
				finalContent = "Готово. Смотрите карточку ниже."
			}
		}
	}

	if s.Allowance != nil {
		s.Allowance.RecordReply(ctx, thread.WorkspaceID, thread.SiteID, model, totalIn, totalOut)
	}
	if strings.TrimSpace(finalContent) == "" && len(cards) > 0 {
		finalContent = "Готово — детали в карточке."
	}
	return Reply{
		Content:     finalContent,
		OfferLead:   shouldOfferLead(persona, history, userText),
		Model:       model,
		TokensIn:    totalIn,
		TokensOut:   totalOut,
		Cards:       cards,
		AgentStatus: toolStageLabel(lastStage),
	}, nil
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
	b.WriteString("\n\nКоммерция: для подбора и покупки товаров используй инструменты search_catalog / cart_* / create_checkout / check_payment_status. Не выдумывай цены и остатки. Перед create_checkout обязательно запроси email или телефон покупателя для чека 54-ФЗ. Параметр amount/price в create_checkout передавать нельзя — сумма считается на сервере.")
	if strings.TrimSpace(contextBlock) != "" {
		b.WriteString("\n\nБаза знаний:\n")
		b.WriteString(contextBlock)
	} else {
		b.WriteString("\n\nБаза знаний: (для этой реплики точных фрагментов нет — опирайся на историю диалога, каталог через инструменты и не начинай разговор заново).")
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
