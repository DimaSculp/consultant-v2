package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

type checkoutRequest struct {
	WorkspaceID string `json:"workspace_id"`
	TierCode    string `json:"tier_code"`
	Provider    string `json:"provider"`
}

func (a *API) handleCheckout(w http.ResponseWriter, r *http.Request) {
	if a.Billing == nil {
		writeError(w, http.StatusServiceUnavailable, "billing unavailable")
		return
	}
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req checkoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	wsID := member.WorkspaceID
	if req.WorkspaceID != "" && req.WorkspaceID != wsID && !member.IsStudioAdmin {
		writeError(w, http.StatusForbidden, "workspace mismatch")
		return
	}
	if member.IsStudioAdmin && req.WorkspaceID != "" {
		wsID = req.WorkspaceID
	}
	ch, url, err := a.Billing.Checkout(r.Context(), wsID, req.TierCode, req.Provider)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "billing unavailable") {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"charge_id": ch.ID, "pay_url": url, "provider_ref": ch.ProviderRef, "status": ch.Status,
	})
}

type callbackRequest struct {
	ProviderRef string `json:"provider_ref"`
	Success     bool   `json:"success"`
}

func (a *API) handleChargeCallback(w http.ResponseWriter, r *http.Request) {
	if a.Billing == nil {
		writeError(w, http.StatusServiceUnavailable, "billing unavailable")
		return
	}
	provider := r.PathValue("provider")
	var req callbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ch, err := a.Billing.HandleCallback(r.Context(), provider, req.ProviderRef, req.Success)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"charge_id": ch.ID, "status": ch.Status, "tier": ch.TierCode})
}
