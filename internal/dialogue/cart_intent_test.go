package dialogue

import (
	"strings"
	"testing"
)

func TestLooksLikeExplicitProductPickRuler(t *testing.T) {
	msg := "хочу купить рулетку"
	if !looksLikeExplicitProductPick(msg) {
		t.Fatal("expected explicit pick for рулетку")
	}
	cands := matchProductCands(msg)
	if len(cands) != 1 || cands[0].query != "рулетка" {
		t.Fatalf("cands=%v", cands)
	}
}

func TestLooksLikeCheckoutIntent(t *testing.T) {
	if !looksLikeCheckoutIntent("Оформить заказ по текущей корзине. Для счёта нужен email или телефон.") {
		t.Fatal("expected checkout intent")
	}
	if looksLikeExplicitProductPick("Оформить заказ по текущей корзине. Для счёта нужен email или телефон.") {
		t.Fatal("checkout should not look like product pick")
	}
}

func TestMatchProductCandsNegation(t *testing.T) {
	msg := "вот перфоратор бош и перчатки, уровень не надо"
	cands := matchProductCands(msg)
	got := map[string]bool{}
	for _, c := range cands {
		got[c.query] = true
	}
	if !got["bosch перфоратор"] || !got["перчатки"] {
		t.Fatalf("expected bosch+gloves, got %v", cands)
	}
	if got["уровень"] {
		t.Fatalf("level should be negated, got %v", cands)
	}
}

func TestLooksLikeBuyRestOfOffer(t *testing.T) {
	msg := "перфоратор есть, остального нет, я бы купил можно с доставкой?"
	if !looksLikeBuyRestOfOffer(msg) {
		t.Fatal("expected buy-rest-of-offer")
	}
	owned := ownedProductKeys(strings.ToLower(msg))
	if len(owned) == 0 {
		t.Fatal("expected owned перфоратор")
	}
	if !productExcludedByOwned("Перфоратор Makita HR2470", owned) {
		t.Fatal("makita should be excluded")
	}
	if !productExcludedByOwned("Перфоратор Bosch GBH 2-26", owned) {
		t.Fatal("bosch should be excluded")
	}
	if productExcludedByOwned("Лазерный уровень Condtrol Neo", owned) {
		t.Fatal("level should stay")
	}
	if productExcludedByOwned("Буры SDS-plus набор 7 шт", owned) {
		t.Fatal("burys should stay")
	}
}

func TestShurikAndConfirmFlow(t *testing.T) {
	msg := "вот давай возьму шурик и диск для распила"
	cands := matchProductCands(strings.ToLower(msg))
	got := map[string]bool{}
	for _, c := range cands {
		got[c.query] = true
	}
	if !got["шуруповёрт"] || !got["диск алмазный"] {
		t.Fatalf("expected screwdriver+disk, got %v", cands)
	}
	if !looksLikeAddMore("мне еще можно шуруповерт добавить в корзину?") {
		t.Fatal("expected add-more")
	}
	if !looksLikeCartConfirmYes("да, состав верный") {
		t.Fatal("expected confirm yes")
	}
	if looksLikeCartConfirmYes("добавь рулетку") {
		t.Fatal("add product is not confirm")
	}
}
