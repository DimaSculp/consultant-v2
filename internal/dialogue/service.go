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
	// CartConfirmed — клиент уже подтвердил состав (это или недавнее «да»); нужен для create_checkout.
	CartConfirmed bool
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

	if persona.TargetAction == "purchase" && s.Commerce != nil {
		thread.CartConfirmed = cartReadyForCheckout(history, userText)
	}

	effectiveUser := userText
	if persona.TargetAction == "purchase" {
		switch {
		case extractContact(userText) != "" && thread.CartConfirmed:
			effectiveUser = userText + "\n\n[Системно: состав уже подтверждён, контакт получен — вызови create_checkout с этим контактом. Не меняй корзину.]"
		case looksLikeCartConfirmYes(userText) && !looksLikeExplicitProductPick(userText) && !looksLikeAddMore(userText) && !looksLikeRemoveFromCart(userText):
			effectiveUser = userText + "\n\n[Системно: клиент подтвердил состав. НЕ вызывай cart_add. Покажи cart_get и попроси email или телефон для счёта. create_checkout — только когда будет контакт.]"
		case looksLikeRemoveFromCart(userText) || looksLikeAddMore(userText) || looksLikeExplicitProductPick(userText) || looksLikeBuyRestOfOffer(userText):
			effectiveUser = userText + "\n\n[Системно: измени корзину по просьбе (cart_add / cart_remove). Затем cart_get и обязательно спроси подтверждение состава («всё верно?»). Не выставляй счёт.]"
		case looksLikeCheckoutIntent(userText):
			effectiveUser = userText + "\n\n[Системно: сначала покажи текущую корзину (cart_get) и попроси подтвердить состав. Счёт только после «да» и контакта.]"
		case looksLikeTaskRequest(userText):
			effectiveUser = userText + "\n\n[Системно: вызови search_catalog по релевантным запросам из каталога (шуруповёрт, диск, перфоратор…) и предложи конкретные позиции с ценой. Не выдумывай товары вне search.]"
		}
	}
	msgs := s.buildMessages(persona, history, effectiveUser, contextBlock)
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

	if persona.TargetAction == "purchase" && s.Commerce != nil {
		cards, lastStage, finalContent = s.applyPurchaseGuards(ctx, thread, history, userText, cards, lastStage, finalContent)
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
	if persona.TargetAction == "purchase" {
		b.WriteString(CommerceGoal)
	} else {
		b.WriteString(DefaultGoal)
	}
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
	if s.Commerce != nil {
		if persona.TargetAction == "purchase" {
			b.WriteString("\n\nКоммерция (tool calling): на задачу клиента сразу search_catalog и предложи SKU с ценой. Когда клиент выбрал («возьму X», «да», «добавь») — сразу cart_add на каждую позицию (можно title/sku), затем cart_get, затем предложи счёт и create_checkout после контакта. Не invent product_id. Не передавай amount/price в create_checkout. Не отвечай «не смог добавить», пока реально не вызвал cart_add.")
		} else {
			b.WriteString("\n\nКоммерция (tool calling): search_catalog → предложи товары → cart_add(product_id из search) → cart_get → спроси контакт → create_checkout. Нельзя invent product_id. Нельзя передавать amount/price в create_checkout. Если клиент назвал товар словами — сначала search_catalog, потом cart_add.")
		}
	}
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

func looksLikeTaskRequest(text string) bool {
	low := strings.ToLower(text)
	for _, k := range []string{
		"плитк", "ремонт", "уклад", "снять", "демонтаж", "сверл", "штроб",
		"что нужно", "что надо", "какой инструмент", "подбери", "посовет",
	} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func looksLikeCheckoutIntent(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if isBareCartYesPhrase(low) {
		return false
	}
	for _, k := range []string{
		"оформить заказ", "оформи заказ", "оформить счёт", "оформить счет",
		"выстави счёт", "выстави счет", "к оплате", "хочу оплатить", "создай счёт", "создай счет",
	} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

const cartConfirmMarker = "подтвердите состав"

func isBareCartYesPhrase(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	low = strings.Trim(low, ".!,?…")
	switch low {
	case "да", "давай", "хорошо", "ок", "окей", "верно", "согласен", "подтверждаю",
		"да оформляем", "да, оформляем", "всё верно", "все верно", "всё ок", "все ок",
		"подходит", "оформляем", "беру", "yes", "ok", "okay",
		"подтвердить состав", "да, состав верный", "состав верный":
		return true
	}
	for _, k := range []string{"состав верн", "всё верн", "все верн", "подтверждаю состав", "да, верн"} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func looksLikeCartConfirmYes(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if looksLikeAddMore(low) || looksLikeRemoveFromCart(low) {
		return false
	}
	if len(matchProductCands(low)) > 0 {
		return false
	}
	// Inline buy-rest check without calling looksLikeCheckoutIntent (avoids recursion).
	if buyRestSignals(low) {
		return false
	}
	return isBareCartYesPhrase(low)
}

func lastAssistantAskedCartConfirm(history []Turn) bool {
	last := strings.ToLower(lastAssistantContent(history))
	return strings.Contains(last, cartConfirmMarker) ||
		(strings.Contains(last, "состав") && (strings.Contains(last, "верн") || strings.Contains(last, "подтверд")))
}

func lastAssistantAskedContact(history []Turn) bool {
	last := strings.ToLower(lastAssistantContent(history))
	return strings.Contains(last, "email") || strings.Contains(last, "телефон") || strings.Contains(last, "контакт")
}

func historyHasCartConfirm(history []Turn) bool {
	confirmed := false
	for _, t := range history {
		if t.Role != "user" {
			continue
		}
		if looksLikeAddMore(t.Content) || looksLikeRemoveFromCart(t.Content) ||
			looksLikeExplicitProductPick(t.Content) || looksLikeBuyRestOfOffer(t.Content) {
			confirmed = false
			continue
		}
		if looksLikeCartConfirmYes(t.Content) {
			confirmed = true
		}
	}
	return confirmed
}

func cartReadyForCheckout(history []Turn, userText string) bool {
	if looksLikeCartConfirmYes(userText) {
		return true
	}
	if extractContact(userText) != "" && (historyHasCartConfirm(history) || looksLikeCartConfirmYes(userText)) {
		return true
	}
	return false
}

func looksLikeAddMore(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "добав") || strings.Contains(low, "ещё") ||
		strings.Contains(low, "еще") || strings.Contains(low, "плюс ") ||
		strings.Contains(low, "также") || strings.Contains(low, "еше")
}

func looksLikeRemoveFromCart(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "убер") || strings.Contains(low, "удал") ||
		strings.Contains(low, "вычер") || strings.Contains(low, "убери") ||
		strings.Contains(low, "без ") && (strings.Contains(low, "из корзин") || strings.Contains(low, "убер"))
}

func looksLikeExplicitProductPick(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if looksLikeBuyRestOfOffer(low) {
		return false
	}
	return len(matchProductCands(low)) > 0
}

func buyRestSignals(low string) bool {
	hasRest := strings.Contains(low, "остальн") || strings.Contains(low, "кроме") ||
		strings.Contains(low, "без перфоратор") || strings.Contains(low, "всё кроме") ||
		strings.Contains(low, "все кроме")
	hasOwn := len(ownedProductKeys(low)) > 0
	hasBuy := strings.Contains(low, "купл") || strings.Contains(low, "возьм") ||
		strings.Contains(low, "добав") || strings.Contains(low, "доставк") ||
		strings.Contains(low, "беру") || strings.Contains(low, "можно") ||
		strings.Contains(low, "оформ") || strings.Contains(low, "в корзин")
	return (hasRest || hasOwn) && hasBuy
}

// looksLikeBuyRestOfOffer — «перфоратор есть, остального нет, куплю» относительно прошлого оффера.
func looksLikeBuyRestOfOffer(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	for _, k := range []string{"оформить заказ", "оформить счёт", "оформить счет", "выстави счёт", "создай счёт"} {
		if strings.Contains(low, k) {
			return false
		}
	}
	return buyRestSignals(low)
}

// looksLikePurchaseChoice — короткое подтверждение («да», «добавь») без явных SKU.
func looksLikePurchaseChoice(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if looksLikeCheckoutIntent(low) || looksLikeExplicitProductPick(low) || looksLikeBuyRestOfOffer(low) {
		return false
	}
	if isShortAffirmation(low) {
		return true
	}
	for _, k := range []string{"возьму", "беру", "добавь", "добавить", "в корзину", "этот", "эту", "первы", "второ"} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

func ownershipKeys() []string {
	return []string{
		"перфоратор", "уровен", "буры", "перчат", "шуруп", "болгар",
		"рулетк", "диск", "очки", "макита", "бош", "makita", "bosch",
	}
}

func ownedProductKeys(low string) []string {
	var out []string
	for _, k := range ownershipKeys() {
		if alreadyHaveNear(low, k) {
			out = append(out, k)
		}
	}
	return out
}

func alreadyHaveNear(low, key string) bool {
	idx := strings.Index(low, key)
	if idx < 0 {
		return false
	}
	start := idx - 16
	if start < 0 {
		start = 0
	}
	end := idx + len(key) + 20
	if end > len(low) {
		end = len(low)
	}
	win := low[start:end]
	return strings.Contains(win, "есть") || strings.Contains(win, "имею") ||
		strings.Contains(win, "свой") || strings.Contains(win, "своя") ||
		strings.Contains(win, "уже ") || strings.Contains(win, "имеется") ||
		strings.Contains(win, "в наличии у")
}

func productExcludedByOwned(title string, owned []string) bool {
	hay := strings.ToLower(title)
	for _, k := range owned {
		switch k {
		case "уровен":
			if strings.Contains(hay, "уровен") {
				return true
			}
		case "бош", "bosch":
			if strings.Contains(hay, "bosch") || strings.Contains(hay, "бош") {
				return true
			}
		case "макита", "makita":
			if strings.Contains(hay, "makita") || strings.Contains(hay, "макита") {
				return true
			}
		default:
			if strings.Contains(hay, k) {
				return true
			}
		}
	}
	return false
}

func hasCartCard(cards []AgentCard) bool {
	for _, c := range cards {
		if c.Type == "cart" {
			return true
		}
	}
	return false
}

func hasPaymentCard(cards []AgentCard) bool {
	for _, c := range cards {
		if c.Type == "payment_link" {
			return true
		}
	}
	return false
}

type productCand struct{ key, query string }

func productCandList() []productCand {
	return []productCand{
		{"бош", "bosch перфоратор"},
		{"bosch", "bosch перфоратор"},
		{"макита", "makita перфоратор"},
		{"makita", "makita перфоратор"},
		{"перчат", "перчатки"},
		{"шурик", "шуруповёрт"},
		{"шуруповерт", "шуруповёрт"},
		{"шуруповёрт", "шуруповёрт"},
		{"шуруп", "шуруповёрт"},
		{"болгар", "ушм"},
		{"уровен", "уровень"},
		{"рулетк", "рулетка"},
		{"буры", "буры sds"},
		{"диск", "диск алмазный"},
		{"очки", "очки защитные"},
		{"dewalt", "dewalt шуруповёрт"},
		{"dewält", "dewalt шуруповёрт"},
		{"metabo", "metabo"},
		{"stanley", "stanley рулетка"},
		{"стенли", "stanley рулетка"},
	}
}

func matchProductCands(low string) []productCand {
	var out []productCand
	seen := map[string]bool{}
	for _, c := range productCandList() {
		if !strings.Contains(low, c.key) || negatedNear(low, c.key) {
			continue
		}
		if seen[c.query] {
			continue
		}
		seen[c.query] = true
		out = append(out, c)
	}
	return out
}

func negatedNear(low, key string) bool {
	idx := strings.Index(low, key)
	if idx < 0 {
		return false
	}
	start := idx - 12
	if start < 0 {
		start = 0
	}
	end := idx + len(key) + 24
	if end > len(low) {
		end = len(low)
	}
	win := low[start:end]
	return strings.Contains(win, "не надо") || strings.Contains(win, "не нуж") ||
		strings.Contains(win, "без "+key) || strings.Contains(win, "не бери") ||
		alreadyHaveNear(low, key)
}

func lastAssistantContent(history []Turn) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "assistant" && strings.TrimSpace(history[i].Content) != "" {
			return history[i].Content
		}
	}
	return ""
}

func (s *Service) productsOfferedInText(ctx context.Context, thread Thread, text string) ([]commerce.Product, error) {
	all, err := s.Commerce.SearchProducts(ctx, thread.WorkspaceID, thread.SiteID, "", "", 0, false)
	if err != nil {
		return nil, err
	}
	low := strings.ToLower(text)
	var out []commerce.Product
	for _, p := range all {
		title := strings.ToLower(strings.TrimSpace(p.Title))
		if title == "" {
			continue
		}
		if strings.Contains(low, title) {
			out = append(out, p)
			continue
		}
		// SKU in text (GBH 2-26 etc. rarely — keep as weak fallback)
		sku := strings.ToLower(p.SKU)
		if len(sku) >= 5 && strings.Contains(low, sku) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Service) setCartFromLastOffer(ctx context.Context, thread Thread, history []Turn, userText string) (commerce.Cart, error) {
	offerText := lastAssistantContent(history)
	if offerText == "" {
		return commerce.Cart{}, fmt.Errorf("no prior offer")
	}
	offered, err := s.productsOfferedInText(ctx, thread, offerText)
	if err != nil || len(offered) == 0 {
		return commerce.Cart{}, fmt.Errorf("no offered products")
	}
	owned := ownedProductKeys(strings.ToLower(userText))
	var ids []string
	seen := map[string]bool{}
	for _, p := range offered {
		if productExcludedByOwned(p.Title, owned) {
			continue
		}
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		ids = append(ids, p.ID)
	}
	if len(ids) == 0 {
		return commerce.Cart{}, fmt.Errorf("nothing left to buy")
	}
	return s.Commerce.SetCartProducts(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, ids)
}

func (s *Service) resolveCandIDs(ctx context.Context, thread Thread, userText string) ([]string, error) {
	cands := matchProductCands(strings.ToLower(userText))
	if len(cands) == 0 {
		return nil, fmt.Errorf("nothing to add")
	}
	var ids []string
	seen := map[string]bool{}
	for _, c := range cands {
		id, err := s.Commerce.ResolveProductID(ctx, thread.WorkspaceID, thread.SiteID, c.query)
		if err != nil || seen[id] {
			continue
		}
		// Prefer in-stock when resolving ambiguous screwdriver etc.
		if p, err := s.Commerce.SearchProducts(ctx, thread.WorkspaceID, thread.SiteID, c.query, "", 0, true); err == nil && len(p) > 0 {
			id = p[0].ID
			for _, x := range p {
				if strings.Contains(strings.ToLower(x.Title), "dewalt") || strings.Contains(strings.ToLower(x.Title), "шуруп") {
					id = x.ID
					break
				}
			}
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("nothing to add")
	}
	return ids, nil
}

func (s *Service) setCartFromUserText(ctx context.Context, thread Thread, userText string) (commerce.Cart, []string, error) {
	ids, err := s.resolveCandIDs(ctx, thread, userText)
	if err != nil {
		return commerce.Cart{}, nil, err
	}
	var cart commerce.Cart
	if looksLikeAddMore(userText) {
		for _, id := range ids {
			cart, err = s.Commerce.AddToCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, id, 1)
			if err != nil {
				return commerce.Cart{}, nil, err
			}
		}
	} else {
		cart, err = s.Commerce.SetCartProducts(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, ids)
		if err != nil {
			return commerce.Cart{}, nil, err
		}
	}
	titles := make([]string, 0, len(cart.Lines))
	for _, line := range cart.Lines {
		titles = append(titles, line.Product.Title)
	}
	return cart, titles, nil
}

func (s *Service) removeFromUserText(ctx context.Context, thread Thread, userText string) (commerce.Cart, error) {
	ids, err := s.resolveCandIDs(ctx, thread, userText)
	if err != nil {
		return commerce.Cart{}, err
	}
	var cart commerce.Cart
	for _, id := range ids {
		cart, err = s.Commerce.RemoveFromCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, id)
		if err != nil {
			return commerce.Cart{}, err
		}
	}
	return cart, nil
}

func (s *Service) applyPurchaseGuards(ctx context.Context, thread Thread, history []Turn, userText string, cards []AgentCard, lastStage, finalContent string) ([]AgentCard, string, string) {
	// 1) Cart edits — then always re-ask confirmation.
	switch {
	case looksLikeRemoveFromCart(userText) && looksLikeExplicitProductPick(userText):
		if cart, err := s.removeFromUserText(ctx, thread, userText); err == nil {
			return []AgentCard{cartCard(cart)}, "cart_remove", formatCartConfirmReply(cart)
		}
	case looksLikeBuyRestOfOffer(userText):
		if cart, err := s.setCartFromLastOffer(ctx, thread, history, userText); err == nil && len(cart.Lines) > 0 {
			return []AgentCard{cartCard(cart)}, "cart_add", formatCartConfirmReply(cart)
		}
	case looksLikeExplicitProductPick(userText) || looksLikeAddMore(userText):
		if cart, _, err := s.setCartFromUserText(ctx, thread, userText); err == nil && len(cart.Lines) > 0 {
			return []AgentCard{cartCard(cart)}, "cart_add", formatCartConfirmReply(cart)
		}
	}

	cart, err := s.Commerce.GetCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID)
	if err != nil {
		return cards, lastStage, finalContent
	}

	// 2) Explicit «да» after confirm ask → ask contact (no invoice yet).
	if looksLikeCartConfirmYes(userText) && len(cart.Lines) > 0 {
		if contact := extractContact(userText); contact != "" && thread.CartConfirmed {
			if order, err := s.Commerce.CreateOrderAndCheckout(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, contact); err == nil {
				return []AgentCard{paymentCard(order)}, "create_checkout",
					fmt.Sprintf("Счёт на %s готов. Можно оплатить по кнопке ниже.", commerce.FormatRub(order.TotalKopeks))
			}
		}
		return []AgentCard{cartCard(cart)}, "cart_get", formatAskContactAfterConfirm(cart)
	}

	// 3) Contact after confirmed composition → invoice.
	if contact := extractContact(userText); contact != "" && len(cart.Lines) > 0 {
		if thread.CartConfirmed || historyHasCartConfirm(history) {
			thread.CartConfirmed = true
			if order, err := s.Commerce.CreateOrderAndCheckout(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, contact); err == nil {
				return []AgentCard{paymentCard(order)}, "create_checkout",
					fmt.Sprintf("Счёт на %s готов. Можно оплатить по кнопке ниже.", commerce.FormatRub(order.TotalKopeks))
			}
		}
		// Contact without confirm → show cart and ask to confirm first.
		return []AgentCard{cartCard(cart)}, "cart_get", formatCartConfirmReply(cart)
	}

	// 4) «Оформить заказ» without confirm → show cart + ask confirm.
	if looksLikeCheckoutIntent(userText) && len(cart.Lines) > 0 {
		return []AgentCard{cartCard(cart)}, "cart_get", formatCartConfirmReply(cart)
	}

	// 5) Sync lying LLM prose to real cart after tool mutations.
	if len(cart.Lines) > 0 && (hasCartCard(cards) || lastStage == "cart_add" || lastStage == "cart_get" || lastStage == "cart_remove") {
		if !hasPaymentCard(cards) {
			return []AgentCard{cartCard(cart)}, lastStage, formatCartConfirmReply(cart)
		}
	}
	return cards, lastStage, finalContent
}

func formatCartConfirmReply(cart commerce.Cart) string {
	var b strings.Builder
	if len(cart.Lines) == 0 {
		return "Корзина пуста. Напишите, какой товар добавить из каталога."
	}
	b.WriteString("Сейчас в корзине:\n")
	for _, line := range cart.Lines {
		b.WriteString("• ")
		b.WriteString(line.Product.Title)
		b.WriteString(" — ")
		b.WriteString(commerce.FormatRub(line.Product.PriceKopeks))
		b.WriteByte('\n')
	}
	b.WriteString("\nИтого: ")
	b.WriteString(commerce.FormatRub(cart.TotalKopeks))
	b.WriteString(".\n\nПодтвердите состав заказа. Если всё верно — напишите «да». Чтобы изменить — напишите, что убрать или добавить.")
	return b.String()
}

func formatAskContactAfterConfirm(cart commerce.Cart) string {
	return fmt.Sprintf(
		"Состав подтверждён, итого %s.\nДля счёта напишите email или телефон — сразу выставлю оплату в чате.",
		commerce.FormatRub(cart.TotalKopeks),
	)
}

func (s *Service) finishCheckoutIntent(ctx context.Context, thread Thread, userText string, cards []AgentCard, lastStage, finalContent string) ([]AgentCard, string, string) {
	cart, err := s.Commerce.GetCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID)
	if err != nil || len(cart.Lines) == 0 {
		return cards, lastStage, "Корзина пуста. Напишите, какой товар добавить — например «шуруповёрт» или «рулетка»."
	}
	if !thread.CartConfirmed {
		return []AgentCard{cartCard(cart)}, "cart_get", formatCartConfirmReply(cart)
	}
	if contact := extractContact(userText); contact != "" {
		order, err := s.Commerce.CreateOrderAndCheckout(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, contact)
		if err == nil {
			return []AgentCard{paymentCard(order)}, "create_checkout",
				fmt.Sprintf("Счёт на %s готов. Можно оплатить по кнопке ниже.", commerce.FormatRub(order.TotalKopeks))
		}
	}
	if hasPaymentCard(cards) {
		return cards, lastStage, finalContent
	}
	return []AgentCard{cartCard(cart)}, "cart_get", formatAskContactAfterConfirm(cart)
}

func extractContact(text string) string {
	text = strings.TrimSpace(text)
	if err := commerce.ValidateContact(text); err == nil {
		return text
	}
	// email embedded in a longer sentence
	fields := strings.Fields(text)
	for _, f := range fields {
		f = strings.Trim(f, ".,;:!?<>()[]\"'")
		if err := commerce.ValidateContact(f); err == nil {
			return f
		}
	}
	return ""
}

func formatAutoCartReply(cart commerce.Cart, titles []string) string {
	return formatCartReplyWithDelivery(cart, "")
}

const demoDeliveryRub int64 = 490
const demoDeliveryFreeFromRub int64 = 15000

func formatCartReplyWithDelivery(cart commerce.Cart, userText string) string {
	var b strings.Builder
	b.WriteString("Добавил в корзину:\n")
	for _, line := range cart.Lines {
		b.WriteString("• ")
		b.WriteString(line.Product.Title)
		b.WriteString(" — ")
		b.WriteString(commerce.FormatRub(line.Product.PriceKopeks))
		b.WriteByte('\n')
	}
	goodsRub := cart.TotalKopeks / 100
	b.WriteString("\nТовары: ")
	b.WriteString(commerce.FormatRub(cart.TotalKopeks))
	wantDelivery := strings.Contains(strings.ToLower(userText), "доставк")
	if wantDelivery {
		if goodsRub >= demoDeliveryFreeFromRub {
			b.WriteString("\nДоставка по Москве: бесплатно (заказ от 15 000 ₽).")
			b.WriteString("\nИтого с доставкой: ")
			b.WriteString(commerce.FormatRub(cart.TotalKopeks))
		} else {
			b.WriteString("\nДоставка по Москве: ")
			b.WriteString(commerce.FormatRub(demoDeliveryRub * 100))
			b.WriteString(" (в счёте товары; доставку подтвердит менеджер или включим отдельной позицией).")
			b.WriteString("\nТовары + доставка ориентир: ")
			b.WriteString(commerce.FormatRub(cart.TotalKopeks + demoDeliveryRub*100))
		}
	} else {
		b.WriteString(".")
	}
	b.WriteString("\nДля счёта напишите email или телефон — оформлю оплату в чате.")
	return b.String()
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
