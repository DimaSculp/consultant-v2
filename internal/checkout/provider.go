package checkout

import "context"

// CheckoutProvider is the socket for YooKassa MCP (or stub) payment creation.
// On hackathon day swap StubCheckoutProvider → MCPYooKassaProvider in appboot.
type CheckoutProvider interface {
	CreatePayment(ctx context.Context, req CreatePaymentRequest) (PaymentResult, error)
	GetPaymentStatus(ctx context.Context, externalPaymentID string) (string, error)
}

type OrderItem struct {
	ProductID string `json:"product_id"`
	SKU       string `json:"sku"`
	Title     string `json:"title"`
	Qty       int    `json:"qty"`
	PriceKop  int64  `json:"price_kopeks"`
	VATCode   int    `json:"vat_code"`
}

type CreatePaymentRequest struct {
	OrderID         string
	IdempotenceKey  string
	TotalKopeks     int64
	Currency        string // "RUB"
	CustomerContact string
	Description     string
	Items           []OrderItem
}

type PaymentResult struct {
	ExternalPaymentID string
	PaymentURL        string
	Status            string // pending | succeeded | canceled
}
