package billing

import (
	"context"
	"testing"
)

func TestCheckoutCallbackRefund(t *testing.T) {
	svc := NewService()
	ctx := context.Background()
	ch, url, err := svc.Checkout(ctx, "ws", "business", "kassa")
	if err != nil || url == "" {
		t.Fatalf("checkout err=%v url=%q", err, url)
	}
	got, err := svc.HandleCallback(ctx, "kassa", ch.ProviderRef, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "succeeded" || svc.ActiveTier("ws") != "business" {
		t.Fatalf("got=%+v active=%s", got, svc.ActiveTier("ws"))
	}
	ref, err := svc.Refund(ctx, ch.ID)
	if err != nil || ref.Status != "refunded" {
		t.Fatalf("refund=%+v err=%v", ref, err)
	}
}
