package httpapi

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/754studio/consultant-v2/internal/billing"
)

type StudioSettings struct {
	mu   sync.Mutex
	data map[string]string
}

func NewStudioSettings() *StudioSettings {
	return &StudioSettings{data: map[string]string{}}
}

func (s *StudioSettings) Set(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = value
}

func (s *StudioSettings) Snapshot() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for k, v := range s.data {
		out[k] = v
	}
	return out
}

func (a *API) requireStudioAdmin(r *http.Request) bool {
	member, err := a.memberFromRequest(r)
	if err != nil {
		return false
	}
	return member.IsStudioAdmin
}

func (a *API) handleStudioTiers(w http.ResponseWriter, r *http.Request) {
	if !a.requireStudioAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tiers": billing.DefaultTiers})
}

func (a *API) handleStudioSettingsGet(w http.ResponseWriter, r *http.Request) {
	if !a.requireStudioAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Studio == nil {
		writeJSON(w, http.StatusOK, map[string]any{"settings": map[string]string{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": a.Studio.Snapshot()})
}

type settingsUpdate struct {
	Settings map[string]string `json:"settings"`
}

func (a *API) handleStudioSettingsPut(w http.ResponseWriter, r *http.Request) {
	if !a.requireStudioAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Studio == nil {
		a.Studio = NewStudioSettings()
	}
	var req settingsUpdate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	for k, v := range req.Settings {
		a.Studio.Set(k, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": a.Studio.Snapshot()})
}

type refundRequest struct {
	ChargeID string `json:"charge_id"`
}

func (a *API) handleStudioRefund(w http.ResponseWriter, r *http.Request) {
	if !a.requireStudioAdmin(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Billing == nil {
		writeError(w, http.StatusServiceUnavailable, "billing unavailable")
		return
	}
	var req refundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ch, err := a.Billing.Refund(r.Context(), req.ChargeID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"charge_id": ch.ID, "status": ch.Status})
}
