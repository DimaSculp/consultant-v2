package allowance

import (
	"context"
	"sync"
	"time"
)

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

type Service struct {
	mu     sync.Mutex
	events []Event
	Limits map[string]int // workspaceID -> monthly reply limit
	Now    func() time.Time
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
	_ = ctx
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, Event{
		WorkspaceID: workspaceID,
		SiteID:      siteID,
		Kind:        "reply",
		Quantity:    1,
		Model:       model,
		TokensIn:    tokensIn,
		TokensOut:   tokensOut,
		OccurredAt:  s.now(),
	})
}

func (s *Service) Usage(workspaceID string) (used, limit int) {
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
