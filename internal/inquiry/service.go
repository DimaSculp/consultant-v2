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

type Store interface {
	Insert(ctx context.Context, in Inquiry) (Inquiry, error)
	Get(ctx context.Context, id string) (Inquiry, error)
	List(ctx context.Context, workspaceID, siteID string) ([]Inquiry, error)
	UpdateStatus(ctx context.Context, workspaceID, id, status string) error
}

type memoryStore struct {
	mu    sync.Mutex
	items []Inquiry
}

func (s *memoryStore) Insert(_ context.Context, in Inquiry) (Inquiry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in.ID = uuid.NewString()
	in.Status = "new"
	in.CreatedAt = time.Now().UTC()
	s.items = append(s.items, in)
	return in, nil
}

func (s *memoryStore) Get(_ context.Context, id string) (Inquiry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.items {
		if it.ID == id {
			return it, nil
		}
	}
	return Inquiry{}, fmt.Errorf("inquiry not found")
}

func (s *memoryStore) List(_ context.Context, workspaceID, siteID string) ([]Inquiry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Inquiry
	for _, it := range s.items {
		if it.WorkspaceID == workspaceID && (siteID == "" || it.SiteID == siteID) {
			out = append(out, it)
		}
	}
	return out, nil
}

func (s *memoryStore) UpdateStatus(_ context.Context, workspaceID, id, status string) error {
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

type AsyncNotifier interface {
	EnqueueNotifyInquiry(ctx context.Context, in Inquiry) error
}

type Service struct {
	Store    Store
	Notifier Notifier
	Queue    AsyncNotifier
}

func NewService() *Service {
	return &Service{Store: &memoryStore{}}
}

func (s *Service) Create(ctx context.Context, in Inquiry) (Inquiry, error) {
	if in.WorkspaceID == "" || in.SiteID == "" {
		return Inquiry{}, fmt.Errorf("inquiry: missing workspace/site")
	}
	if strings.TrimSpace(in.Phone) == "" && strings.TrimSpace(in.Email) == "" {
		return Inquiry{}, fmt.Errorf("inquiry: phone or email required")
	}
	store := s.Store
	if store == nil {
		store = &memoryStore{}
		s.Store = store
	}
	created, err := store.Insert(ctx, in)
	if err != nil {
		return Inquiry{}, err
	}
	if s.Queue != nil {
		if err := s.Queue.EnqueueNotifyInquiry(ctx, created); err == nil {
			return created, nil
		}
		// Redis/queue down — sync fallback so заявки не теряются.
	}
	if s.Notifier != nil {
		_ = s.Notifier.NotifyInquiry(ctx, created)
	}
	return created, nil
}

func (s *Service) List(workspaceID, siteID string) []Inquiry {
	if s.Store == nil {
		return nil
	}
	out, _ := s.Store.List(context.Background(), workspaceID, siteID)
	return out
}

func (s *Service) UpdateStatus(workspaceID, id, status string) error {
	if s.Store == nil {
		return fmt.Errorf("inquiry not found")
	}
	return s.Store.UpdateStatus(context.Background(), workspaceID, id, status)
}
