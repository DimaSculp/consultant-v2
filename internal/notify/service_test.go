package notify

import (
	"context"
	"testing"

	"github.com/754studio/consultant-v2/internal/inquiry"
)

func TestNotifyInquiryAllChannels(t *testing.T) {
	email := &MemoryChannel{ChannelName: "email"}
	tg := &MemoryChannel{ChannelName: "telegram"}
	max := &MemoryChannel{ChannelName: "max"}
	crm := &MemoryChannel{ChannelName: "crm"}
	svc := &Service{Channels: []Channel{email, tg, max, crm}}
	err := svc.NotifyInquiry(context.Background(), inquiry.Inquiry{
		WorkspaceID: "ws", SiteID: "site", Name: "Ann", Phone: "+7000",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range []*MemoryChannel{email, tg, max, crm} {
		if len(ch.Messages) != 1 {
			t.Fatalf("%s messages=%d", ch.ChannelName, len(ch.Messages))
		}
	}
}
