package notify

import (
	"context"
	"fmt"
	"sync"

	"github.com/754studio/consultant-v2/internal/inquiry"
)

type Channel interface {
	Name() string
	Send(ctx context.Context, workspaceID string, msg string) error
}

type MemoryChannel struct {
	ChannelName string
	mu          sync.Mutex
	Messages    []string
}

func (m *MemoryChannel) Name() string { return m.ChannelName }

func (m *MemoryChannel) Send(_ context.Context, _ string, msg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Messages = append(m.Messages, msg)
	return nil
}

type Service struct {
	Channels []Channel
}

func (s *Service) NotifyInquiry(ctx context.Context, in inquiry.Inquiry) error {
	msg := fmt.Sprintf("New inquiry: %s / %s / %s (site %s)", in.Name, in.Phone, in.Email, in.SiteID)
	var first error
	for _, ch := range s.Channels {
		if err := ch.Send(ctx, in.WorkspaceID, msg); err != nil && first == nil {
			first = err
		}
	}
	return first
}
