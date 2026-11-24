package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/llm"
	"github.com/754studio/consultant-v2/internal/notify"
)

func TestInstallOriginAndTurn(t *testing.T) {
	lib := &library.Service{Repo: library.NewMemoryRepository(), Embedder: library.HashEmbedder{}, ChunkSize: 100, Overlap: 10}
	_, _ = lib.IngestText(t.Context(), library.IngestFileInput{
		WorkspaceID: "ws", SiteID: "site", Title: "t", Content: "Price is 1000 rubles.",
	})
	email := &notify.MemoryChannel{ChannelName: "email"}
	inq := &inquiry.Service{Notifier: &notify.Service{Channels: []notify.Channel{email}}}
	api := &API{
		Installs: NewInstallStore(),
		Dialogue: &dialogue.Service{Library: lib, LLM: llm.FakeChat{Reply: "Стоимость 1000 рублей."}, Allowance: &allowance.Service{}},
		Inquiry:  inq,
	}
	api.Installs.Put(InstallRecord{Key: "ik1", WorkspaceID: "ws", SiteID: "site", AllowedOrigin: []string{"https://client.test"}, Title: "Bot"})
	mux := NewMux(api)

	bad := httptest.NewRequest(http.MethodGet, "/v1/installs/ik1/config", nil)
	bad.Header.Set("Origin", "https://evil.test")
	badRR := httptest.NewRecorder()
	mux.ServeHTTP(badRR, bad)
	if badRR.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden, got %d", badRR.Code)
	}

	okReq := httptest.NewRequest(http.MethodGet, "/v1/installs/ik1/config", nil)
	okReq.Header.Set("Origin", "https://client.test")
	okRR := httptest.NewRecorder()
	mux.ServeHTTP(okRR, okReq)
	if okRR.Code != http.StatusOK {
		t.Fatalf("config=%d body=%s", okRR.Code, okRR.Body.String())
	}

	turn := httptest.NewRequest(http.MethodPost, "/v1/installs/ik1/turns", bytes.NewReader([]byte(`{"message":"price?"}`)))
	turn.Header.Set("Origin", "https://client.test")
	turn.Header.Set("Content-Type", "application/json")
	turnRR := httptest.NewRecorder()
	mux.ServeHTTP(turnRR, turn)
	if turnRR.Code != http.StatusOK {
		t.Fatalf("turn=%d body=%s", turnRR.Code, turnRR.Body.String())
	}

	lead := httptest.NewRequest(http.MethodPost, "/v1/installs/ik1/inquiries", bytes.NewReader([]byte(`{"name":"A","phone":"+1"}`)))
	lead.Header.Set("Origin", "https://client.test")
	lead.Header.Set("Content-Type", "application/json")
	leadRR := httptest.NewRecorder()
	mux.ServeHTTP(leadRR, lead)
	if leadRR.Code != http.StatusCreated {
		t.Fatalf("inquiry=%d body=%s", leadRR.Code, leadRR.Body.String())
	}
	if len(email.Messages) != 1 {
		t.Fatalf("notify messages=%d", len(email.Messages))
	}
}
