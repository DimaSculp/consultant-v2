package dialogue

import "testing"

func TestMockPaymentCardForMessage(t *testing.T) {
	if _, ok := MockPaymentCardForMessage("Сколько стоит?"); ok {
		t.Fatal("price question should not emit card")
	}
	if _, ok := MockPaymentCardForMessage("Хочу оплатить Старт"); ok {
		t.Fatal("start tier should not emit invoice card")
	}
	card, ok := MockPaymentCardForMessage("Хочу оплатить тариф Бизнес")
	if !ok || card.Amount != "5 000 ₽" || card.URL != "#mock-pay" {
		t.Fatalf("business card=%+v ok=%v", card, ok)
	}
	card, ok = MockPaymentCardForMessage("Оформить счёт на Про")
	if !ok || card.Amount != "10 000 ₽" {
		t.Fatalf("pro card=%+v ok=%v", card, ok)
	}
}
