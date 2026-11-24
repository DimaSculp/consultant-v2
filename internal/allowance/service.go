package allowance

import (
	"context"
	"database/sql"
	"sync"
	"time"
)

type Service struct {
	mu     sync.Mutex
	events []Event
	Limits map[string]int
	Now    func() time.Time
	DB     *sql.DB
}

type Event struct {
	WorkspaceID string
	SiteID      string
	Kind        string
	Quantity    int
	Model       string
	TokensIn    int
	TokensOut   int
	OccurredAt  time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) SetLimit(workspaceID string, monthlyReplies int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Limits == nil {
		s.Limits = map[string]int{}
	}
	s.Limits[workspaceID] = monthlyReplies
}

func (s *Service) CanReply(workspaceID string) bool {
	if s.DB != nil {
		return s.canReplySQL(workspaceID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	limit, ok := s.Limits[workspaceID]
	if !ok {
		limit = 500
	}
	used := 0
	y, m, _ := s.now().Date()
	for _, e := range s.events {
		ey, em, _ := e.OccurredAt.Date()
		if e.WorkspaceID == workspaceID && e.Kind == "reply" && ey == y && em == m {
			used += e.Quantity
		}
	}
	return used < limit
}

func (s *Service) RecordReply(ctx context.Context, workspaceID, siteID, model string, tokensIn, tokensOut int) {
	if s.DB != nil {
		s.recordSQL(ctx, workspaceID, siteID, model, tokensIn, tokensOut)
		return
	}
	_ = ctx
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, Event{
		WorkspaceID: workspaceID, SiteID: siteID, Kind: "reply", Quantity: 1,
		Model: model, TokensIn: tokensIn, TokensOut: tokensOut, OccurredAt: s.now(),
	})
}

func (s *Service) Usage(workspaceID string) (used, limit int) {
	if s.DB != nil {
		return s.usageSQL(workspaceID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	limit, ok := s.Limits[workspaceID]
	if !ok {
		limit = 500
	}
	y, m, _ := s.now().Date()
	for _, e := range s.events {
		ey, em, _ := e.OccurredAt.Date()
		if e.WorkspaceID == workspaceID && e.Kind == "reply" && ey == y && em == m {
			used += e.Quantity
		}
	}
	return used, limit
}

func (s *Service) canReplySQL(workspaceID string) bool {
	used, limit := s.usageSQL(workspaceID)
	return used < limit
}

func (s *Service) monthlyLimitSQL(workspaceID string) int {
	var limit sql.NullInt64
	_ = s.DB.QueryRow(`
		SELECT t.monthly_replies FROM entitlements e
		JOIN tiers t ON t.id = e.tier_id WHERE e.workspace_id = $1::uuid`, workspaceID).Scan(&limit)
	if !limit.Valid {
		return 500
	}
	return int(limit.Int64)
}

func (s *Service) usageSQL(workspaceID string) (used, limit int) {
	limit = s.monthlyLimitSQL(workspaceID)
	y, m, _ := s.now().Date()
	start := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	_ = s.DB.QueryRow(`
		SELECT COALESCE(SUM(quantity), 0) FROM allowance_events
		WHERE workspace_id = $1::uuid AND kind = 'reply' AND occurred_at >= $2`,
		workspaceID, start).Scan(&used)
	return used, limit
}

func (s *Service) recordSQL(ctx context.Context, workspaceID, siteID, model string, tokensIn, tokensOut int) {
	_, _ = s.DB.ExecContext(ctx, `
		INSERT INTO allowance_events (workspace_id, site_id, kind, quantity, model, tokens_in, tokens_out, occurred_at)
		VALUES ($1::uuid, NULLIF($2, '')::uuid, 'reply', 1, $3, $4, $5, $6)`,
		workspaceID, siteID, model, tokensIn, tokensOut, s.now())
}
