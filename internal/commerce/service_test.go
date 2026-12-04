package commerce

import (
	"context"
	"testing"

	"github.com/754studio/consultant-v2/internal/checkout"
)

func TestValidateContact(t *testing.T) {
	if err := ValidateContact(""); err == nil {
		t.Fatal("empty should fail")
	}
	if err := ValidateContact("user@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateContact("+7 999 123-45-67"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateContact("not-a-contact"); err == nil {
		t.Fatal("garbage should fail")
	}
}

func TestFormatRub(t *testing.T) {
	if got := FormatRub(500000); got != "5000 ₽" {
		t.Fatalf("got %q", got)
	}
}

func TestStubCheckoutIdempotentStatus(t *testing.T) {
	stub := checkout.NewStubCheckoutProvider("http://127.0.0.1:8080")
	res, err := stub.CreatePayment(context.Background(), checkout.CreatePaymentRequest{
		OrderID: "o1", IdempotenceKey: "k1", TotalKopeks: 10000, Currency: "RUB",
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := stub.GetPaymentStatus(context.Background(), res.ExternalPaymentID)
	if err != nil || st != "pending" {
		t.Fatalf("status=%s err=%v", st, err)
	}
	if err := stub.MarkSucceeded(res.ExternalPaymentID); err != nil {
		t.Fatal(err)
	}
	st, err = stub.GetPaymentStatus(context.Background(), res.ExternalPaymentID)
	if err != nil || st != "succeeded" {
		t.Fatalf("status=%s err=%v", st, err)
	}
}

func TestCartIdempotenceKeyStable(t *testing.T) {
	cart := Cart{
		Lines: []CartLine{
			{Product: Product{ID: "b", PriceKopeks: 100}, Quantity: 2},
			{Product: Product{ID: "a", PriceKopeks: 50}, Quantity: 1},
		},
	}
	k1 := cartIdempotenceKey("t1", cart, "a@b.c")
	k2 := cartIdempotenceKey("t1", cart, "a@b.c")
	if k1 != k2 {
		t.Fatal("unstable key")
	}
	k3 := cartIdempotenceKey("t1", cart, "other@b.c")
	if k1 == k3 {
		t.Fatal("contact should change key")
	}
}
