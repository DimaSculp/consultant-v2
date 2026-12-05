package commerce

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/754studio/consultant-v2/internal/checkout"
)

type Service struct {
	Repo     *Repository
	Checkout checkout.CheckoutProvider
}

func (s *Service) SearchProducts(ctx context.Context, workspaceID, siteID, query, category string, maxPriceKopeks int64, inStockOnly bool) ([]Product, error) {
	return s.Repo.SearchProducts(ctx, workspaceID, siteID, query, category, maxPriceKopeks, inStockOnly)
}

// ResolveProductID accepts UUID, SKU, or title fragment from the LLM.
func (s *Service) ResolveProductID(ctx context.Context, workspaceID, siteID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("product_id required")
	}
	if _, err := s.Repo.GetProduct(ctx, workspaceID, siteID, ref); err == nil {
		return ref, nil
	}
	found, err := s.Repo.SearchProducts(ctx, workspaceID, siteID, ref, "", 0, false)
	if err != nil {
		return "", err
	}
	if len(found) == 0 {
		return "", fmt.Errorf("product not found: %s", ref)
	}
	tokens := searchTokens(ref)
	bestID := found[0].ID
	bestScore := -1
	for _, p := range found {
		hay := strings.ToLower(p.Title + " " + p.SKU + " " + p.Category)
		if strings.EqualFold(p.SKU, ref) || strings.EqualFold(p.Title, ref) {
			return p.ID, nil
		}
		score := 0
		for _, t := range tokens {
			if strings.Contains(hay, t) {
				score++
			}
			if alt, ok := brandAliases[t]; ok && strings.Contains(hay, alt) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestID = p.ID
		}
	}
	return bestID, nil
}

func (s *Service) AddToCart(ctx context.Context, workspaceID, siteID, threadID, productID string, qty int) (Cart, error) {
	if qty <= 0 {
		qty = 1
	}
	resolved, err := s.ResolveProductID(ctx, workspaceID, siteID, productID)
	if err != nil {
		return Cart{}, err
	}
	p, err := s.Repo.GetProduct(ctx, workspaceID, siteID, resolved)
	if err != nil {
		return Cart{}, fmt.Errorf("product not found")
	}
	if qty > p.Stock {
		return Cart{}, fmt.Errorf("not enough stock: available %d", p.Stock)
	}
	if err := s.Repo.UpsertCartLine(ctx, workspaceID, siteID, threadID, resolved, qty); err != nil {
		return Cart{}, err
	}
	return s.Repo.GetCart(ctx, workspaceID, siteID, threadID)
}

func (s *Service) RemoveFromCart(ctx context.Context, workspaceID, siteID, threadID, productID string) (Cart, error) {
	if err := s.Repo.RemoveCartLine(ctx, threadID, productID); err != nil {
		return Cart{}, err
	}
	return s.Repo.GetCart(ctx, workspaceID, siteID, threadID)
}

func (s *Service) ClearCart(ctx context.Context, threadID string) error {
	return s.Repo.ClearCart(ctx, threadID)
}

// SetCartProducts replaces the cart with exactly these product IDs (qty 1 each).
func (s *Service) SetCartProducts(ctx context.Context, workspaceID, siteID, threadID string, productIDs []string) (Cart, error) {
	if err := s.Repo.ClearCart(ctx, threadID); err != nil {
		return Cart{}, err
	}
	for _, id := range productIDs {
		if _, err := s.AddToCart(ctx, workspaceID, siteID, threadID, id, 1); err != nil {
			return Cart{}, err
		}
	}
	return s.Repo.GetCart(ctx, workspaceID, siteID, threadID)
}

func (s *Service) GetCart(ctx context.Context, workspaceID, siteID, threadID string) (Cart, error) {
	return s.Repo.GetCart(ctx, workspaceID, siteID, threadID)
}

var contactRe = regexp.MustCompile(`(?i)^(?:\+?\d[\d\s\-()]{8,}\d|[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,})$`)

func ValidateContact(contact string) error {
	c := strings.TrimSpace(contact)
	if c == "" {
		return fmt.Errorf("customer_contact required (email or phone for 54-FZ receipt)")
	}
	compact := strings.ReplaceAll(c, " ", "")
	if contactRe.MatchString(c) || contactRe.MatchString(compact) {
		return nil
	}
	// soft phone: digits only length
	digits := regexp.MustCompile(`\d`).FindAllString(c, -1)
	if len(digits) >= 10 {
		return nil
	}
	if strings.Contains(c, "@") && strings.Contains(c, ".") {
		return nil
	}
	return fmt.Errorf("customer_contact must be email or phone")
}

func cartIdempotenceKey(threadID string, cart Cart, contact string) string {
	parts := make([]string, 0, len(cart.Lines)+2)
	parts = append(parts, threadID, strings.TrimSpace(contact))
	lines := append([]CartLine(nil), cart.Lines...)
	sort.Slice(lines, func(i, j int) bool { return lines[i].Product.ID < lines[j].Product.ID })
	for _, l := range lines {
		parts = append(parts, fmt.Sprintf("%s:%d:%d", l.Product.ID, l.Quantity, l.Product.PriceKopeks))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:16])
}

// CreateOrderAndCheckout never accepts amount from LLM — prices from products only.
func (s *Service) CreateOrderAndCheckout(ctx context.Context, workspaceID, siteID, threadID, customerContact string) (Order, error) {
	if err := ValidateContact(customerContact); err != nil {
		return Order{}, err
	}
	cart, err := s.Repo.GetCart(ctx, workspaceID, siteID, threadID)
	if err != nil {
		return Order{}, err
	}
	if len(cart.Lines) == 0 {
		return Order{}, fmt.Errorf("cart is empty")
	}
	for _, l := range cart.Lines {
		if l.Quantity > l.Product.Stock {
			return Order{}, fmt.Errorf("not enough stock for %s", l.Product.Title)
		}
	}
	key := cartIdempotenceKey(threadID, cart, customerContact)
	if existing, ok, err := s.Repo.FindPendingOrder(ctx, threadID, key); err != nil {
		return Order{}, err
	} else if ok {
		return existing, nil
	}

	items := make([]checkout.OrderItem, 0, len(cart.Lines))
	var total int64
	for _, l := range cart.Lines {
		lineTotal := l.Product.PriceKopeks * int64(l.Quantity)
		total += lineTotal
		items = append(items, checkout.OrderItem{
			ProductID: l.Product.ID,
			SKU:       l.Product.SKU,
			Title:     l.Product.Title,
			Qty:       l.Quantity,
			PriceKop:  l.Product.PriceKopeks,
			VATCode:   l.Product.VATCode,
		})
	}
	o := Order{
		WorkspaceID:     workspaceID,
		SiteID:          siteID,
		ThreadID:        threadID,
		CustomerContact: strings.TrimSpace(customerContact),
		Items:           items,
		TotalKopeks:     total,
		Status:          "pending",
		IdempotenceKey:  key,
	}
	o, err = s.Repo.InsertOrder(ctx, o)
	if err != nil {
		return Order{}, err
	}
	if s.Checkout == nil {
		return Order{}, fmt.Errorf("checkout provider not configured")
	}
	pay, err := s.Checkout.CreatePayment(ctx, checkout.CreatePaymentRequest{
		OrderID:         o.ID,
		IdempotenceKey:  o.IdempotenceKey,
		TotalKopeks:     o.TotalKopeks,
		Currency:        "RUB",
		CustomerContact: o.CustomerContact,
		Description:     fmt.Sprintf("Заказ %s", o.ID),
		Items:           items,
	})
	if err != nil {
		return Order{}, err
	}
	o.ExternalPaymentID = pay.ExternalPaymentID
	o.PaymentURL = pay.PaymentURL
	o.Status = pay.Status
	if o.Status == "" {
		o.Status = "pending"
	}
	if err := s.Repo.UpdateOrderPayment(ctx, o.ID, o.ExternalPaymentID, o.PaymentURL, o.Status); err != nil {
		return Order{}, err
	}
	return o, nil
}

func (s *Service) CheckOrderStatus(ctx context.Context, workspaceID, siteID, orderID string) (Order, error) {
	o, err := s.Repo.GetOrder(ctx, workspaceID, siteID, orderID)
	if err != nil {
		return Order{}, err
	}
	if o.ExternalPaymentID == "" || s.Checkout == nil {
		return o, nil
	}
	st, err := s.Checkout.GetPaymentStatus(ctx, o.ExternalPaymentID)
	if err != nil {
		return o, err
	}
	if st != o.Status {
		o.Status = st
		_ = s.Repo.UpdateOrderPayment(ctx, o.ID, o.ExternalPaymentID, o.PaymentURL, st)
	}
	return o, nil
}
