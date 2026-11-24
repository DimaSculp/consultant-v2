package inquiry

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Inquiry struct {
	ID          string
	WorkspaceID string
	SiteID      string
	ThreadID    string
	Name        string
	Phone       string
	Email       string
	Status      string
	CreatedAt   time.Time
}

type Notifier interface {
	NotifyInquiry(ctx context.Context, in Inquiry) error
}

type Service struct {
	mu       sync.Mutex
	items    []Inquiry
	Notifier Notifier
}

func (s *Service) Create(ctx context.Context, in Inquiry) (Inquiry, error) {
	if in.WorkspaceID == "" || in.SiteID == "" {
		return Inquiry{}, fmt.Errorf("inquiry: missing workspace/site")
	}
	if strings.TrimSpace(in.Phone) == "" && strings.TrimSpace(in.Email) == "" {
		return Inquiry{}, fmt.Errorf("inquiry: phone or email required")
	}
	in.ID = uuid.NewString()
	in.Status = "new"
	in.CreatedAt = time.Now().UTC()
	s.mu.Lock()
	s.items = append(s.items, in)
	s.mu.Unlock()
	if s.Notifier != nil {
		_ = s.Notifier.NotifyInquiry(ctx, in)
	}
	return in, nil
}

func (s *Service) List(workspaceID, siteID string) []Inquiry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Inquiry
	for _, it := range s.items {
		if it.WorkspaceID == workspaceID && (siteID == "" || it.SiteID == siteID) {
			out = append(out, it)
		}
	}
	return out
}

func (s *Service) UpdateStatus(workspaceID, id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, it := range s.items {
		if it.ID == id && it.WorkspaceID == workspaceID {
			s.items[i].Status = status
			return nil
		}
	}
	return fmt.Errorf("inquiry not found")
}
