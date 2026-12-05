package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/install"
	"github.com/google/uuid"
)

type InstallRecord struct {
	Key           string
	WorkspaceID   string
	SiteID        string
	AllowedOrigin []string
	Title         string
}

type InstallStore struct {
	mu    sync.Mutex
	byKey map[string]InstallRecord
}

func NewInstallStore() *InstallStore {
	return &InstallStore{byKey: map[string]InstallRecord{}}
}

func (s *InstallStore) Put(rec InstallRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byKey[rec.Key] = rec
}

func (s *InstallStore) Get(key string) (InstallRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byKey[key]
	return rec, ok
}

type turnRequest struct {
	Message  string `json:"message"`
	ThreadID string `json:"thread_id"`
	Style    string `json:"style"` // formal | street
}

func (a *API) handleInstallConfig(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.lookupInstall(r)
	if !ok {
		writeError(w, http.StatusNotFound, "install not found")
		return
	}
	if !a.originAllowed(r, rec) {
		writeError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	style := dialogue.NormalizeStyle(r.URL.Query().Get("style"))
	writeJSON(w, http.StatusOK, map[string]any{
		"title":         "754",
		"site_id":       rec.SiteID,
		"bot_name":      dialogue.AssistantName,
		"welcome":       dialogue.WelcomeForStyle(style),
		"starter_chips": dialogue.StarterChipsForStyle(style),
		"style":         style,
		"mode":          "sales",
	})
}

func (a *API) handleSalesBootstrap(w http.ResponseWriter, r *http.Request) {
	if a.Sales == nil {
		writeError(w, http.StatusServiceUnavailable, "sales bootstrap unavailable")
		return
	}
	boot, err := a.Sales.Ensure(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if a.Installs != nil {
		origins := []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://46.149.68.193:3000",
		}
		if extra := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); extra != "" {
			for _, o := range strings.Split(extra, ",") {
				if o = strings.TrimSpace(o); o != "" {
					origins = append(origins, o)
				}
			}
		}
		a.Installs.Put(InstallRecord{
			Key: boot.InstallKey, SiteID: boot.SiteID, Title: boot.Title,
			AllowedOrigin: origins,
		})
	}
	writeJSON(w, http.StatusOK, boot)
}

func (a *API) handleInstallTurn(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.lookupInstall(r)
	if !ok {
		writeError(w, http.StatusNotFound, "install not found")
		return
	}
	if !a.originAllowed(r, rec) {
		writeError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	if a.Dialogue == nil {
		writeError(w, http.StatusServiceUnavailable, "dialogue unavailable")
		return
	}
	var req turnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	threadID := req.ThreadID
	if threadID == "" {
		threadID = uuid.NewString()
	}
	var history []dialogue.Turn
	if a.DB != nil {
		if err := install.EnsureThread(r.Context(), a.DB, threadID, rec.WorkspaceID, rec.SiteID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		stored, err := install.ListTurns(r.Context(), a.DB, threadID, 24)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		history = make([]dialogue.Turn, 0, len(stored))
		for _, t := range stored {
			history = append(history, dialogue.Turn{Role: t.Role, Content: t.Content})
		}
	}
	persona := dialogue.PersonaForStyle(req.Style)
	if a.DB != nil && rec.WorkspaceID != "" && rec.SiteID != "" {
		if prompt, tone, action, err := install.LoadPersona(r.Context(), a.DB, rec.WorkspaceID, rec.SiteID); err == nil && strings.TrimSpace(prompt) != "" {
			persona.SystemPrompt = prompt
			if strings.TrimSpace(tone) != "" {
				persona.Tone = tone
			}
			if strings.TrimSpace(action) != "" {
				persona.TargetAction = action
			}
			// Merchant / demo-store: do not keep 754 sales forbidden/fallback noise.
			if action == "purchase" {
				persona.Forbidden = nil
				persona.Fallback = "Если товара нет в каталоге — скажи честно и предложи аналог через search_catalog."
			}
		}
	}
	reply, err := a.Dialogue.Reply(r.Context(), dialogue.Thread{
		ID: threadID, WorkspaceID: rec.WorkspaceID, SiteID: rec.SiteID,
	}, persona, history, req.Message)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if a.DB != nil {
		_ = install.AppendTurn(r.Context(), a.DB, rec.WorkspaceID, threadID, "user", strings.TrimSpace(req.Message), "", 0, 0)
		_ = install.AppendTurn(r.Context(), a.DB, rec.WorkspaceID, threadID, "assistant", reply.Content, reply.Model, reply.TokensIn, reply.TokensOut)
	}
	out := map[string]any{
		"thread_id":  threadID,
		"content":    reply.Content,
		"offer_lead": reply.OfferLead,
		"model":      reply.Model,
	}
	if reply.AgentStatus != "" {
		out["agent_status"] = reply.AgentStatus
	}
	if len(reply.Cards) > 0 {
		out["cards"] = reply.Cards
	}
	writeJSON(w, http.StatusOK, out)
}

type inquiryRequest struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	ThreadID string `json:"thread_id"`
}

func (a *API) handleInstallInquiry(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.lookupInstall(r)
	if !ok {
		writeError(w, http.StatusNotFound, "install not found")
		return
	}
	if !a.originAllowed(r, rec) {
		writeError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	if a.Inquiry == nil {
		writeError(w, http.StatusServiceUnavailable, "inquiry unavailable")
		return
	}
	var req inquiryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if a.DB != nil && req.ThreadID != "" {
		if err := install.EnsureThread(r.Context(), a.DB, req.ThreadID, rec.WorkspaceID, rec.SiteID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	in, err := a.Inquiry.Create(r.Context(), inquiry.Inquiry{
		WorkspaceID: rec.WorkspaceID,
		SiteID:      rec.SiteID,
		ThreadID:    req.ThreadID,
		Name:        req.Name,
		Phone:       req.Phone,
		Email:       req.Email,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": in.ID, "status": in.Status})
}

func (a *API) handleInstallTranscription(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.lookupInstall(r)
	if !ok {
		writeError(w, http.StatusNotFound, "install not found")
		return
	}
	if !a.originAllowed(r, rec) {
		writeError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	// STT provider wiring comes later; accept raw body and echo placeholder.
	writeJSON(w, http.StatusOK, map[string]any{"text": ""})
}

func (a *API) lookupInstall(r *http.Request) (InstallRecord, bool) {
	key := r.PathValue("installKey")
	if a.InstallSQL != nil {
		rec, err := a.InstallSQL.Get(r.Context(), key)
		if err == nil {
			return InstallRecord{
				Key: rec.Key, WorkspaceID: rec.WorkspaceID, SiteID: rec.SiteID,
				AllowedOrigin: rec.AllowedOrigin, Title: rec.Title,
			}, true
		}
	}
	if a.Installs == nil {
		return InstallRecord{}, false
	}
	return a.Installs.Get(key)
}

func (a *API) originAllowed(r *http.Request, rec InstallRecord) bool {
	if len(rec.AllowedOrigin) == 0 {
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	for _, o := range rec.AllowedOrigin {
		if strings.EqualFold(o, origin) {
			return true
		}
	}
	return false
}
