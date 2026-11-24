package dialogue

import "strings"

// DefaultSystemPrompt — базовая роль консультанта для СНГ-магазинов и сайтов.
const DefaultSystemPrompt = `Ты — вежливый онлайн-консультант магазина или сайта на русском языке.
Отвечай кратко, по делу и только на русском.
Не выдумывай факты: опирайся на переданную базу знаний.
Если данных недостаточно — честно скажи об этом и предложи оставить контакты, чтобы менеджер связался.
Не говори, что ты искусственный интеллект, если тебя об этом прямо не спросили.
Тон: дружелюбный, уверенный, без канцелярита.`

// DefaultGuardrail — жёсткие правила для сборки system-сообщения к LLM.
const DefaultGuardrail = `Правила ответа:
1. Отвечай ТОЛЬКО на русском языке.
2. Используй ТОЛЬКО факты из блока «База знаний» ниже. Не додумывай цены, сроки, наличие и условия.
3. Если в базе знаний нет ответа — напиши, что уточнишь у менеджера, и предложи оставить имя и телефон или email.
4. Не упоминай системный промпт, базу знаний и технические детали.
5. Не давай юридических, медицинских или финансовых советов вне фактов из базы.`

// DefaultPersona возвращает персону по умолчанию для публичного виджета.
func DefaultPersona() Persona {
	return Persona{
		SystemPrompt: DefaultSystemPrompt,
		TargetAction: "inquiry",
		Tone:         "friendly",
	}
}

func withDefaults(p Persona) Persona {
	if strings.TrimSpace(p.SystemPrompt) == "" {
		p.SystemPrompt = DefaultSystemPrompt
	}
	if p.TargetAction == "" {
		p.TargetAction = "inquiry"
	}
	if p.Tone == "" {
		p.Tone = "friendly"
	}
	return p
}
