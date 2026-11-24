package billing

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Tier struct {
	Code           string
	PriceRub       int
	MonthlyReplies int
	SitesLimit     int
	VoiceMinutes   int
}

var DefaultTiers = []Tier{
	{Code: "start", PriceRub: 4900, MonthlyReplies: 300, SitesLimit: 1, VoiceMinutes: 0},
	{Code: "business", PriceRub: 7900, MonthlyReplies: 500, SitesLimit: 3, VoiceMinutes: 60},
	{Code: "studio", PriceRub: 12900, MonthlyReplies: 1000, SitesLimit: 5, VoiceMinutes: 200},
}

type Charge struct {
	ID          string
	WorkspaceID string
	TierCode    string
	Provider    string
	ProviderRef string
	AmountRub   int
	Status      string
	CreatedAt   time.Time
}

type Service struct {
	mu      sync.Mutex
	charges map[string]Charge
	active  map[string]string // workspace -> tier code
}

func NewService() *Service {
	return &Service{charges: map[string]Charge{}, active: map[string]string{}}
}

func (s *Service) Checkout(_ context.Context, workspaceID, tierCode, provider string) (Charge, string, error) {
	tier, ok := tierByCode(tierCode)
	if !ok {
		return Charge{}, "", fmt.Errorf("unknown tier")
	}
	if provider != "kassa" && provider != "tbank" {
		return Charge{}, "", fmt.Errorf("unknown provider")
	}
	ch := Charge{
		ID: uuid.NewString(), WorkspaceID: workspaceID, TierCode: tierCode,
		Provider: provider, AmountRub: tier.PriceRub, Status: "pending", CreatedAt: time.Now().UTC(),
	}
	ch.ProviderRef = "ref_" + ch.ID
	s.mu.Lock()
	s.charges[ch.ID] = ch
	s.mu.Unlock()
	payURL := fmt.Sprintf("https://pay.example/%s/%s", provider, ch.ProviderRef)
	return ch, payURL, nil
}

func (s *Service) HandleCallback(_ context.Context, provider, providerRef string, success bool) (Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, ch := range s.charges {
		if ch.Provider == provider && ch.ProviderRef == providerRef {
			if success {
				ch.Status = "succeeded"
				s.active[ch.WorkspaceID] = ch.TierCode
			} else {
				ch.Status = "failed"
			}
			s.charges[id] = ch
			return ch, nil
		}
	}
	return Charge{}, fmt.Errorf("charge not found")
}

func (s *Service) Refund(_ context.Context, chargeID string) (Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.charges[chargeID]
	if !ok {
		return Charge{}, fmt.Errorf("charge not found")
	}
	ch.Status = "refunded"
	s.charges[chargeID] = ch
	return ch, nil
}

func (s *Service) ActiveTier(workspaceID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[workspaceID]
}

func tierByCode(code string) (Tier, bool) {
	for _, t := range DefaultTiers {
		if t.Code == code {
			return t, true
		}
	}
	return Tier{}, false
}
