package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/754studio/consultant-v2/internal/allowance"
	"github.com/754studio/consultant-v2/internal/billing"
	"github.com/754studio/consultant-v2/internal/checkout"
	"github.com/754studio/consultant-v2/internal/commerce"
	"github.com/754studio/consultant-v2/internal/dialogue"
	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/754studio/consultant-v2/internal/install"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/notify"
	"github.com/754studio/consultant-v2/internal/salesboot"
	"github.com/754studio/consultant-v2/internal/workspace"
)

// API holds HTTP dependencies for 754Studio.
type API struct {
	Workspace     *workspace.Service
	Dialogue      *dialogue.Service
	Inquiry       *inquiry.Service
	Billing       *billing.Service
	Allowance     *allowance.Service
	Installs      *InstallStore
	InstallSQL    *install.SQLStore
	Studio        *StudioSettings
	Library       *library.Service
	Commerce      *commerce.Service
	CheckoutStub  *checkout.StubCheckoutProvider // demo succeed; nil if MCP provider used
	DB            *sql.DB
	LinkCodes     *notify.LinkCodeStore
	MaxToken      string
	TelegramToken string
	Sales         *salesboot.Seeder
}

// NewMux wires HTTP routes for 754Studio.
func NewMux(api *API) *http.ServeMux {
	if api == nil {
		api = &API{}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /openapi.yaml", handleOpenAPI)
	mux.HandleFunc("GET /docs", handleSwaggerUI)

	if api.Workspace != nil {
		mux.HandleFunc("POST /v1/auth/register", api.handleRegister)
		mux.HandleFunc("POST /v1/auth/login", api.handleLogin)
		mux.HandleFunc("POST /v1/auth/logout", api.handleLogout)
		mux.HandleFunc("GET /v1/auth/me", api.handleMe)
		mux.HandleFunc("POST /v1/auth/password/forgot", api.handlePasswordForgot)
		mux.HandleFunc("POST /v1/auth/password/reset", api.handlePasswordReset)
	}

	mux.HandleFunc("GET /v1/sites", api.handleListSites)
	mux.HandleFunc("POST /v1/sites", api.handleCreateSite)
	mux.HandleFunc("GET /v1/sites/{siteID}", api.handleGetSite)
	mux.HandleFunc("PATCH /v1/sites/{siteID}", api.handleUpdateSite)
	mux.HandleFunc("GET /v1/sites/{siteID}/library", api.handleListLibrary)
	mux.HandleFunc("POST /v1/sites/{siteID}/library/text", api.handleIngestText)
	mux.HandleFunc("POST /v1/sites/{siteID}/library/markdown", api.handleIngestMarkdown)
	mux.HandleFunc("DELETE /v1/sites/{siteID}/library/{documentID}", api.handleDeleteLibraryDoc)
	mux.HandleFunc("GET /v1/sites/{siteID}/products", api.handleSiteProducts)

	mux.HandleFunc("GET /v1/billing/tiers", api.handlePublicTiers)
	mux.HandleFunc("GET /v1/billing/subscription", api.handleSubscription)
	mux.HandleFunc("GET /v1/billing/usage", api.handleUsage)
	mux.HandleFunc("POST /v1/charges/checkout", api.handleCheckout)
	mux.HandleFunc("POST /v1/charges/callbacks/{provider}", api.handleChargeCallback)

	mux.HandleFunc("GET /v1/workspace/notify", api.handleNotifyGet)
	mux.HandleFunc("PUT /v1/workspace/notify", api.handleNotifyPut)
	mux.HandleFunc("POST /v1/notify/link-codes", api.handleCreateLinkCode)
	mux.HandleFunc("POST /v1/notify/max/webhook", api.handleMaxWebhook)
	mux.HandleFunc("POST /v1/notify/telegram/webhook", api.handleTelegramWebhook)

	mux.HandleFunc("GET /v1/public/754/bootstrap", api.handleSalesBootstrap)
	mux.HandleFunc("GET /v1/public/demo-store/bootstrap", api.handleDemoStoreBootstrap)
	mux.HandleFunc("GET /v1/installs/{installKey}/config", api.handleInstallConfig)
	mux.HandleFunc("GET /v1/installs/{installKey}/products", api.handleInstallProducts)
	mux.HandleFunc("POST /v1/installs/{installKey}/turns", api.handleInstallTurn)
	mux.HandleFunc("POST /v1/installs/{installKey}/inquiries", api.handleInstallInquiry)
	mux.HandleFunc("POST /v1/installs/{installKey}/transcriptions", api.handleInstallTranscription)
	mux.HandleFunc("GET /v1/demo/stub-pay/{paymentID}", api.handleStubPayGet)
	mux.HandleFunc("POST /v1/demo/stub-pay/{paymentID}/succeed", api.handleStubPaySucceed)

	mux.HandleFunc("GET /v1/studio/tiers", api.handleStudioTiers)
	mux.HandleFunc("GET /v1/studio/settings", api.handleStudioSettingsGet)
	mux.HandleFunc("PUT /v1/studio/settings", api.handleStudioSettingsPut)
	mux.HandleFunc("POST /v1/studio/refunds", api.handleStudioRefund)

	return mux
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "product": "754Studio"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
