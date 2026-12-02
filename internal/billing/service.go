package billing

import (
	"context"
	"database/sql"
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
	{Code: "start", PriceRub: 3500, MonthlyReplies: 300, SitesLimit: 1, VoiceMinutes: 0},
	{Code: "business", PriceRub: 5000, MonthlyReplies: 500, SitesLimit: 1, VoiceMinutes: 60},
	{Code: "studio", PriceRub: 10000, MonthlyReplies: 1000, SitesLimit: 3, VoiceMinutes: 200},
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

type Store interface {
	InsertCharge(ctx context.Context, ch Charge) (Charge, error)
	UpdateCharge(ctx context.Context, ch Charge) error
	FindByProviderRef(ctx context.Context, provider, ref string) (Charge, error)
	FindByID(ctx context.Context, id string) (Charge, error)
	SetActiveTier(ctx context.Context, workspaceID, tierCode string) error
	ActiveTier(ctx context.Context, workspaceID string) (string, error)
}

type memoryStore struct {
	mu      sync.Mutex
	charges map[string]Charge
	active  map[string]string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{charges: map[string]Charge{}, active: map[string]string{}}
}

func (s *memoryStore) InsertCharge(_ context.Context, ch Charge) (Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch.ID == "" {
		ch.ID = uuid.NewString()
	}
	s.charges[ch.ID] = ch
	return ch, nil
}

func (s *memoryStore) UpdateCharge(_ context.Context, ch Charge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.charges[ch.ID] = ch
	return nil
}

func (s *memoryStore) FindByProviderRef(_ context.Context, provider, ref string) (Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.charges {
		if ch.Provider == provider && ch.ProviderRef == ref {
			return ch, nil
		}
	}
	return Charge{}, fmt.Errorf("charge not found")
}

func (s *memoryStore) FindByID(_ context.Context, id string) (Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.charges[id]
	if !ok {
		return Charge{}, fmt.Errorf("charge not found")
	}
	return ch, nil
}

func (s *memoryStore) SetActiveTier(_ context.Context, workspaceID, tierCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[workspaceID] = tierCode
	return nil
}

func (s *memoryStore) ActiveTier(_ context.Context, workspaceID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[workspaceID], nil
}

type SQLStore struct {
	DB *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{DB: db} }

func (s *SQLStore) InsertCharge(ctx context.Context, ch Charge) (Charge, error) {
	var tierID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id::text FROM tiers WHERE code = $1`, ch.TierCode).Scan(&tierID); err != nil {
		return Charge{}, fmt.Errorf("tier: %w", err)
	}
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO charges (workspace_id, tier_id, provider, provider_ref, amount_rub, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING id::text, created_at`,
		ch.WorkspaceID, tierID, ch.Provider, ch.ProviderRef, ch.AmountRub, ch.Status,
	).Scan(&ch.ID, &ch.CreatedAt)
	return ch, err
}

func (s *SQLStore) UpdateCharge(ctx context.Context, ch Charge) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE charges SET provider_ref = $2, status = $3, updated_at = now() WHERE id = $1::uuid`,
		ch.ID, ch.ProviderRef, ch.Status)
	return err
}

func (s *SQLStore) FindByProviderRef(ctx context.Context, provider, ref string) (Charge, error) {
	var ch Charge
	err := s.DB.QueryRowContext(ctx, `
		SELECT c.id::text, c.workspace_id::text, t.code, c.provider, COALESCE(c.provider_ref, ''), c.amount_rub, c.status, c.created_at
		FROM charges c JOIN tiers t ON t.id = c.tier_id
		WHERE c.provider = $1 AND c.provider_ref = $2`, provider, ref,
	).Scan(&ch.ID, &ch.WorkspaceID, &ch.TierCode, &ch.Provider, &ch.ProviderRef, &ch.AmountRub, &ch.Status, &ch.CreatedAt)
	return ch, err
}

func (s *SQLStore) FindByID(ctx context.Context, id string) (Charge, error) {
	var ch Charge
	err := s.DB.QueryRowContext(ctx, `
		SELECT c.id::text, c.workspace_id::text, t.code, c.provider, COALESCE(c.provider_ref, ''), c.amount_rub, c.status, c.created_at
		FROM charges c JOIN tiers t ON t.id = c.tier_id WHERE c.id = $1::uuid`, id,
	).Scan(&ch.ID, &ch.WorkspaceID, &ch.TierCode, &ch.Provider, &ch.ProviderRef, &ch.AmountRub, &ch.Status, &ch.CreatedAt)
	return ch, err
}

func (s *SQLStore) SetActiveTier(ctx context.Context, workspaceID, tierCode string) error {
	var tierID string
	if err := s.DB.QueryRowContext(ctx, `SELECT id::text FROM tiers WHERE code = $1`, tierCode).Scan(&tierID); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO entitlements (workspace_id, tier_id, status, current_period_end)
		VALUES ($1::uuid, $2::uuid, 'active', now() + interval '30 days')
		ON CONFLICT (workspace_id) DO UPDATE SET
			tier_id = EXCLUDED.tier_id, status = 'active',
			current_period_end = EXCLUDED.current_period_end, updated_at = now()`,
		workspaceID, tierID)
	return err
}

func (s *SQLStore) ActiveTier(ctx context.Context, workspaceID string) (string, error) {
	var code string
	err := s.DB.QueryRowContext(ctx, `
		SELECT t.code FROM entitlements e JOIN tiers t ON t.id = e.tier_id
		WHERE e.workspace_id = $1::uuid`, workspaceID).Scan(&code)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return code, err
}

type Service struct {
	Store     Store
	Providers map[string]ProviderClient
	ReturnURL string
}

func NewService() *Service {
	return &Service{
		Store: newMemoryStore(),
		Providers: map[string]ProviderClient{
			"kassa": &FakeProvider{NameStr: "kassa"},
			"tbank": &FakeProvider{NameStr: "tbank"},
		},
		ReturnURL: "https://example.test/return",
	}
}

func (s *Service) Checkout(ctx context.Context, workspaceID, tierCode, provider string) (Charge, string, error) {
	tier, ok := tierByCode(tierCode)
	if !ok {
		return Charge{}, "", fmt.Errorf("unknown tier")
	}
	client, ok := s.Providers[provider]
	if !ok || client == nil {
		return Charge{}, "", fmt.Errorf("billing unavailable for provider %q", provider)
	}
	ch := Charge{
		ID: uuid.NewString(), WorkspaceID: workspaceID, TierCode: tierCode,
		Provider: provider, AmountRub: tier.PriceRub, Status: "pending", CreatedAt: time.Now().UTC(),
	}
	store := s.store()
	ch, err := store.InsertCharge(ctx, ch)
	if err != nil {
		return Charge{}, "", err
	}
	ref, payURL, err := client.CreatePayment(ctx, ch.AmountRub, ch.ID, "754Studio "+tierCode, s.ReturnURL)
	if err != nil {
		ch.Status = "failed"
		_ = store.UpdateCharge(ctx, ch)
		return Charge{}, "", err
	}
	ch.ProviderRef = ref
	ch.Status = "pending"
	_ = store.UpdateCharge(ctx, ch)
	return ch, payURL, nil
}

func (s *Service) HandleCallback(ctx context.Context, provider, providerRef string, success bool) (Charge, error) {
	store := s.store()
	ch, err := store.FindByProviderRef(ctx, provider, providerRef)
	if err != nil {
		return Charge{}, err
	}
	if success {
		ch.Status = "succeeded"
		_ = store.SetActiveTier(ctx, ch.WorkspaceID, ch.TierCode)
	} else {
		ch.Status = "failed"
	}
	_ = store.UpdateCharge(ctx, ch)
	return ch, nil
}

func (s *Service) Refund(ctx context.Context, chargeID string) (Charge, error) {
	store := s.store()
	ch, err := store.FindByID(ctx, chargeID)
	if err != nil {
		return Charge{}, err
	}
	client := s.Providers[ch.Provider]
	if client == nil {
		return Charge{}, fmt.Errorf("billing unavailable")
	}
	if err := client.Refund(ctx, ch.ProviderRef, ch.AmountRub); err != nil {
		return Charge{}, err
	}
	ch.Status = "refunded"
	_ = store.UpdateCharge(ctx, ch)
	return ch, nil
}

func (s *Service) ActiveTier(workspaceID string) string {
	code, _ := s.store().ActiveTier(context.Background(), workspaceID)
	return code
}

func (s *Service) store() Store {
	if s.Store == nil {
		s.Store = newMemoryStore()
	}
	return s.Store
}

func tierByCode(code string) (Tier, bool) {
	for _, t := range DefaultTiers {
		if t.Code == code {
			return t, true
		}
	}
	return Tier{}, false
}
