package checkout

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
)

// StubCheckoutProvider — in-memory payments for local/demo until MCP YooKassa.
type StubCheckoutProvider struct {
	mu       sync.RWMutex
	payments map[string]string // id -> status
	baseURL  string
}

func NewStubCheckoutProvider(publicBaseURL string) *StubCheckoutProvider {
	base := publicBaseURL
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	return &StubCheckoutProvider{
		payments: map[string]string{},
		baseURL:  base,
	}
}

func (s *StubCheckoutProvider) CreatePayment(_ context.Context, req CreatePaymentRequest) (PaymentResult, error) {
	id := "stub_pay_" + uuid.NewString()
	s.mu.Lock()
	s.payments[id] = "pending"
	s.mu.Unlock()
	url := fmt.Sprintf("%s/v1/demo/stub-pay/%s", trimSlash(s.baseURL), id)
	return PaymentResult{
		ExternalPaymentID: id,
		PaymentURL:        url,
		Status:            "pending",
	}, nil
}

func (s *StubCheckoutProvider) GetPaymentStatus(_ context.Context, externalPaymentID string) (string, error) {
	s.mu.RLock()
	st, ok := s.payments[externalPaymentID]
	s.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("payment not found")
	}
	return st, nil
}

// MarkSucceeded flips pending → succeeded (demo “I paid” / open stub URL).
func (s *StubCheckoutProvider) MarkSucceeded(externalPaymentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.payments[externalPaymentID]
	if !ok {
		return fmt.Errorf("payment not found")
	}
	if st == "canceled" {
		return fmt.Errorf("payment canceled")
	}
	s.payments[externalPaymentID] = "succeeded"
	return nil
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
