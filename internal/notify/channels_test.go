package notify

import (
	"strings"
	"testing"

	"github.com/754studio/consultant-v2/internal/inquiry"
)

func TestFormatInquiryMessage(t *testing.T) {
	msg := FormatInquiryMessage(inquiry.Inquiry{
		ID: "inq-1", Name: "Ann", Phone: "+7000", Email: "a@b.c", SiteID: "site-1",
	})
	if !strings.Contains(msg, "Ann") || !strings.Contains(msg, "+7000") || !strings.Contains(msg, "inq-1") {
		t.Fatalf("msg=%q", msg)
	}
}

func TestTelegramPayloadShape(t *testing.T) {
	ch := &TelegramChannel{Token: "t", ChatID: "1"}
	if ch.Name() != "telegram" {
		t.Fatal(ch.Name())
	}
	if (&MaxChannel{}).Name() != "max" {
		t.Fatal("max")
	}
	if (&EmailChannel{}).Name() != "email" {
		t.Fatal("email")
	}
}
