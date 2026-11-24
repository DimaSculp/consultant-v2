package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/754studio/consultant-v2/internal/workspace"
)

// API holds HTTP dependencies for 754Studio.
type API struct {
	Workspace *workspace.Service
}

// NewMux wires HTTP routes for 754Studio.
func NewMux(api *API) *http.ServeMux {
	if api == nil {
		api = &API{}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)

	if api.Workspace != nil {
		mux.HandleFunc("POST /v1/auth/register", api.handleRegister)
		mux.HandleFunc("POST /v1/auth/login", api.handleLogin)
		mux.HandleFunc("POST /v1/auth/logout", api.handleLogout)
		mux.HandleFunc("GET /v1/auth/me", api.handleMe)
		mux.HandleFunc("POST /v1/auth/password/forgot", api.handlePasswordForgot)
		mux.HandleFunc("POST /v1/auth/password/reset", api.handlePasswordReset)
	}
	return mux
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "product": "754Studio"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
