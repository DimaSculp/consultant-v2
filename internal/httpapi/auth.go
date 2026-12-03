package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/754studio/consultant-v2/internal/workspace"
)

type authRegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Locale   string `json:"locale"`
}

type authLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type authResetRequest struct {
	Email string `json:"email"`
}

type authResetConfirmRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (a *API) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req authRegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	res, err := a.Workspace.Register(r.Context(), workspace.RegisterInput{
		Email: req.Email, Password: req.Password, Name: req.Name, Locale: req.Locale,
	})
	if errors.Is(err, workspace.ErrEmailTaken) {
		writeError(w, http.StatusConflict, "email taken")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":        res.Token,
		"expires_at":   res.ExpiresAt,
		"member_id":    res.Member.ID,
		"workspace_id": res.Member.WorkspaceID,
		"email":        res.Member.Email,
	})
}

func (a *API) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req authLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	res, err := a.Workspace.Login(r.Context(), req.Email, req.Password)
	if errors.Is(err, workspace.ErrInvalidCredentials) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":        res.Token,
		"expires_at":   res.ExpiresAt,
		"member_id":    res.Member.ID,
		"workspace_id": res.Member.WorkspaceID,
		"email":        res.Member.Email,
	})
}

func (a *API) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	_ = a.Workspace.Logout(r.Context(), token)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleMe(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	out := map[string]any{
		"member_id":       member.ID,
		"workspace_id":    member.WorkspaceID,
		"email":           member.Email,
		"role":            member.Role,
		"is_studio_admin": member.IsStudioAdmin,
	}
	if a.Workspace != nil && a.Workspace.Repo != nil {
		if ent, err := a.Workspace.Repo.GetEntitlement(r.Context(), member.WorkspaceID); err == nil {
			out["subscription"] = map[string]any{
				"status":             ent.Status,
				"tier_code":          ent.TierCode,
				"trial_ends_at":      ent.TrialEndsAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
				"current_period_end": ent.CurrentPeriodEnd.UTC().Format("2006-01-02T15:04:05Z07:00"),
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) handlePasswordForgot(w http.ResponseWriter, r *http.Request) {
	var req authResetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	token, err := a.Workspace.RequestPasswordReset(r.Context(), req.Email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "reset failed")
		return
	}
	// Token returned only for API/dev; production mailer will hide it later.
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reset_token": token})
}

func (a *API) handlePasswordReset(w http.ResponseWriter, r *http.Request) {
	var req authResetConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := a.Workspace.ResetPassword(r.Context(), req.Token, req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, "reset failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) memberFromRequest(r *http.Request) (workspace.Member, error) {
	if a.Workspace == nil {
		return workspace.Member{}, workspace.ErrUnauthorized
	}
	return a.Workspace.Authenticate(r.Context(), bearerToken(r))
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
