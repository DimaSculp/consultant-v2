package commerce

import (
	"fmt"

	"github.com/754studio/consultant-v2/internal/checkout"
)

type Product struct {
	ID          string
	WorkspaceID string
	SiteID      string
	SKU         string
	Title       string
	Description string
	Category    string
	PriceKopeks int64
	Stock       int
	VATCode     int
}

type CartLine struct {
	Product    Product
	Quantity   int
	LineKopeks int64
}

type Cart struct {
	ThreadID    string
	Lines       []CartLine
	TotalKopeks int64
}

type Order struct {
	ID                string
	WorkspaceID       string
	SiteID            string
	ThreadID          string
	CustomerContact   string
	Items             []checkout.OrderItem
	TotalKopeks       int64
	Status            string
	ExternalPaymentID string
	PaymentURL        string
	IdempotenceKey    string
}

func FormatRub(kopeks int64) string {
	rub := kopeks / 100
	kop := kopeks % 100
	if kop == 0 {
		return fmt.Sprintf("%d ₽", rub)
	}
	return fmt.Sprintf("%d,%02d ₽", rub, kop)
}
