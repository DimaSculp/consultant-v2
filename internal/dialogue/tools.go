package dialogue

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/754studio/consultant-v2/internal/commerce"
	"github.com/754studio/consultant-v2/internal/llm"
)

func commerceTools() []llm.ToolDef {
	obj := func(props map[string]any, required []string) llm.ToolParameters {
		if props == nil {
			props = map[string]any{}
		}
		p := llm.ToolParameters{
			"type":       "object",
			"properties": props,
		}
		if len(required) > 0 {
			p["required"] = required
		}
		return p
	}
	return []llm.ToolDef{
		llm.FunctionTool("search_catalog", "Search THIS store catalog. Call before recommending or adding items. Returns product_id, title, price_rub, stock. Never invent SKUs.",
			obj(map[string]any{
				"query":         map[string]any{"type": "string", "description": "e.g. перфоратор Bosch, перчатки, уровень"},
				"max_price_rub": map[string]any{"type": "number"},
				"in_stock_only": map[string]any{"type": "boolean"},
			}, nil)),
		llm.FunctionTool("cart_add", "Add item to cart. Prefer product_id from the latest search_catalog. You may pass title or sku instead — server resolves it. quantity > 0.",
			obj(map[string]any{
				"product_id": map[string]any{"type": "string", "description": "UUID from search_catalog, or title/sku text"},
				"quantity":   map[string]any{"type": "integer"},
			}, []string{"product_id", "quantity"})),
		llm.FunctionTool("cart_remove", "Remove a product from the cart.",
			obj(map[string]any{
				"product_id": map[string]any{"type": "string"},
			}, []string{"product_id"})),
		llm.FunctionTool("cart_get", "Show current cart with totals from the database.",
			obj(map[string]any{}, nil)),
		llm.FunctionTool("create_checkout", "Create payment ONLY after the customer confirmed the cart composition (yes/верно) AND gave email/phone. NEVER pass amount/price. Requires customer_contact.",
			obj(map[string]any{
				"customer_contact": map[string]any{"type": "string", "description": "Email or phone for the receipt"},
			}, []string{"customer_contact"})),
		llm.FunctionTool("check_payment_status", "Check payment status for an order_id returned by create_checkout.",
			obj(map[string]any{
				"order_id": map[string]any{"type": "string"},
			}, []string{"order_id"})),
	}
}

type toolExecResult struct {
	JSON  string
	Cards []AgentCard
	Stage string
}

func (s *Service) runTool(ctx context.Context, thread Thread, call llm.ToolCall) toolExecResult {
	name := call.Function.Name
	args := map[string]any{}
	_ = json.Unmarshal([]byte(call.Function.Arguments), &args)

	if s.Commerce == nil {
		return toolExecResult{JSON: `{"error":"commerce unavailable"}`, Stage: name}
	}

	switch name {
	case "search_catalog":
		query, _ := args["query"].(string)
		inStock := true
		if v, ok := args["in_stock_only"].(bool); ok {
			inStock = v
		}
		var maxKop int64
		if v, ok := args["max_price_rub"].(float64); ok && v > 0 {
			maxKop = int64(v * 100)
		}
		products, err := s.Commerce.SearchProducts(ctx, thread.WorkspaceID, thread.SiteID, query, "", maxKop, inStock)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "search_catalog"}
		}
		type row struct {
			ID       string `json:"product_id"`
			SKU      string `json:"sku"`
			Title    string `json:"title"`
			Category string `json:"category"`
			PriceRub int64  `json:"price_rub"`
			Stock    int    `json:"stock"`
		}
		out := make([]row, 0, len(products))
		for _, p := range products {
			out = append(out, row{ID: p.ID, SKU: p.SKU, Title: p.Title, Category: p.Category, PriceRub: p.PriceKopeks / 100, Stock: p.Stock})
		}
		b, _ := json.Marshal(map[string]any{"products": out})
		return toolExecResult{JSON: string(b), Stage: "search_catalog"}

	case "cart_add":
		pid, _ := args["product_id"].(string)
		qty := intFrom(args["quantity"])
		if qty <= 0 {
			qty = 1
		}
		cart, err := s.Commerce.AddToCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, pid, qty)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "cart_add"}
		}
		return toolExecResult{JSON: cartJSON(cart), Cards: []AgentCard{cartCard(cart)}, Stage: "cart_add"}

	case "cart_remove":
		pid, _ := args["product_id"].(string)
		cart, err := s.Commerce.RemoveFromCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, pid)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "cart_remove"}
		}
		return toolExecResult{JSON: cartJSON(cart), Cards: []AgentCard{cartCard(cart)}, Stage: "cart_remove"}

	case "cart_get":
		cart, err := s.Commerce.GetCart(ctx, thread.WorkspaceID, thread.SiteID, thread.ID)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "cart_get"}
		}
		return toolExecResult{JSON: cartJSON(cart), Cards: []AgentCard{cartCard(cart)}, Stage: "cart_get"}

	case "create_checkout":
		if !thread.CartConfirmed {
			return toolExecResult{
				JSON:  `{"error":"cart not confirmed — show cart, ask «состав верный?», wait for yes, then request contact"}`,
				Stage: "create_checkout",
			}
		}
		contact, _ := args["customer_contact"].(string)
		order, err := s.Commerce.CreateOrderAndCheckout(ctx, thread.WorkspaceID, thread.SiteID, thread.ID, contact)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "create_checkout"}
		}
		b, _ := json.Marshal(map[string]any{
			"order_id": order.ID, "status": order.Status,
			"payment_url": order.PaymentURL, "total_rub": order.TotalKopeks / 100,
			"customer_contact": order.CustomerContact,
		})
		return toolExecResult{JSON: string(b), Cards: []AgentCard{paymentCard(order)}, Stage: "create_checkout"}

	case "check_payment_status":
		oid, _ := args["order_id"].(string)
		order, err := s.Commerce.CheckOrderStatus(ctx, thread.WorkspaceID, thread.SiteID, oid)
		if err != nil {
			return toolExecResult{JSON: errJSON(err), Stage: "check_payment_status"}
		}
		b, _ := json.Marshal(map[string]any{
			"order_id": order.ID, "status": order.Status,
			"payment_url": order.PaymentURL, "total_rub": order.TotalKopeks / 100,
		})
		return toolExecResult{JSON: string(b), Cards: []AgentCard{paymentCard(order)}, Stage: "check_payment_status"}

	default:
		return toolExecResult{JSON: fmt.Sprintf(`{"error":"unknown tool %s"}`, name), Stage: name}
	}
}

func intFrom(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		i, _ := t.Int64()
		return int(i)
	default:
		return 0
	}
}

func errJSON(err error) string {
	b, _ := json.Marshal(map[string]string{"error": err.Error()})
	return string(b)
}

func cartJSON(cart commerce.Cart) string {
	type item struct {
		ProductID string `json:"product_id"`
		Title     string `json:"title"`
		Qty       int    `json:"qty"`
		PriceRub  int64  `json:"price_rub"`
		LineRub   int64  `json:"line_rub"`
	}
	items := make([]item, 0, len(cart.Lines))
	for _, l := range cart.Lines {
		items = append(items, item{
			ProductID: l.Product.ID, Title: l.Product.Title, Qty: l.Quantity,
			PriceRub: l.Product.PriceKopeks / 100, LineRub: l.LineKopeks / 100,
		})
	}
	b, _ := json.Marshal(map[string]any{"items": items, "total_rub": cart.TotalKopeks / 100})
	return string(b)
}

func cartCard(cart commerce.Cart) AgentCard {
	items := make([]any, 0, len(cart.Lines))
	for _, l := range cart.Lines {
		items = append(items, map[string]any{
			"name": l.Product.Title, "qty": l.Quantity, "price": commerce.FormatRub(l.Product.PriceKopeks),
		})
	}
	return AgentCard{
		Type:         "cart",
		Title:        "Корзина",
		Items:        items,
		Total:        commerce.FormatRub(cart.TotalKopeks),
		ConfirmLabel: "Подтвердить состав",
	}
}

func paymentCard(order commerce.Order) AgentCard {
	return AgentCard{
		Type:    "payment_link",
		Title:   "Счёт на оплату",
		Amount:  commerce.FormatRub(order.TotalKopeks),
		URL:     order.PaymentURL,
		Label:   "Оплатить",
		OrderID: order.ID,
		Status:  order.Status,
	}
}

func mergeCards(dst *[]AgentCard, add []AgentCard) {
	for _, c := range add {
		replaced := false
		for i := range *dst {
			if (*dst)[i].Type == c.Type {
				(*dst)[i] = c
				replaced = true
				break
			}
		}
		if !replaced {
			*dst = append(*dst, c)
		}
	}
}

func toolStageLabel(stage string) string {
	switch stage {
	case "search_catalog":
		return "Ищу товары…"
	case "cart_add", "cart_remove", "cart_get":
		return "Обновляю корзину…"
	case "create_checkout":
		return "Формирую счёт…"
	case "check_payment_status":
		return "Проверяю оплату…"
	default:
		if strings.TrimSpace(stage) == "" {
			return ""
		}
		return stage
	}
}
