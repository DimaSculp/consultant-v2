package httpapi

import (
	"net/http"
)

func (a *API) handleSiteProducts(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	siteID := r.PathValue("siteID")
	if err := a.ensureSiteOwned(r, member, siteID); err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	if a.Commerce == nil {
		writeError(w, http.StatusServiceUnavailable, "commerce unavailable")
		return
	}
	products, err := a.Commerce.SearchProducts(r.Context(), member.WorkspaceID, siteID, "", "", 0, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(products))
	for _, p := range products {
		out = append(out, map[string]any{
			"product_id":  p.ID,
			"sku":         p.SKU,
			"title":       p.Title,
			"description": p.Description,
			"category":    p.Category,
			"price_rub":   p.PriceKopeks / 100,
			"stock":       p.Stock,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": out})
}

func (a *API) handleInstallProducts(w http.ResponseWriter, r *http.Request) {
	rec, ok := a.lookupInstall(r)
	if !ok {
		writeError(w, http.StatusNotFound, "install not found")
		return
	}
	if !a.originAllowed(r, rec) {
		writeError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	if a.Commerce == nil {
		writeError(w, http.StatusServiceUnavailable, "commerce unavailable")
		return
	}
	products, err := a.Commerce.SearchProducts(r.Context(), rec.WorkspaceID, rec.SiteID, "", "", 0, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]map[string]any, 0, len(products))
	for _, p := range products {
		out = append(out, map[string]any{
			"product_id": p.ID,
			"sku":        p.SKU,
			"title":      p.Title,
			"description": p.Description,
			"category":   p.Category,
			"price_rub":  p.PriceKopeks / 100,
			"stock":      p.Stock,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": out})
}

func (a *API) handleDemoStoreBootstrap(w http.ResponseWriter, r *http.Request) {
	if a.Sales == nil {
		writeError(w, http.StatusServiceUnavailable, "sales bootstrap unavailable")
		return
	}
	boot, err := a.Sales.EnsureDemoStore(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if a.Installs != nil {
		a.Installs.Put(InstallRecord{
			Key: boot.InstallKey, WorkspaceID: boot.WorkspaceID, SiteID: boot.SiteID, Title: boot.Title,
			AllowedOrigin: []string{
				"http://localhost:3000", "http://127.0.0.1:3000",
			},
		})
	}
	writeJSON(w, http.StatusOK, boot)
}

func (a *API) handleStubPayGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("paymentID")
	if a.CheckoutStub == nil {
		writeError(w, http.StatusServiceUnavailable, "stub checkout unavailable")
		return
	}
	_ = a.CheckoutStub.MarkSucceeded(id)
	st, err := a.CheckoutStub.GetPaymentStatus(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html><html lang="ru"><meta charset="utf-8"><title>Оплата (stub)</title>
<body style="font-family:system-ui;padding:2rem;background:#0b0b0c;color:#eee">
<h1>Демо-оплата ЮKassa (stub)</h1>
<p>Платёж <code>` + id + `</code>: <strong>` + st + `</strong></p>
<p>Вернитесь в чат и нажмите «Я оплатил, проверить».</p>
</body></html>`))
}

func (a *API) handleStubPaySucceed(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("paymentID")
	if a.CheckoutStub == nil {
		writeError(w, http.StatusServiceUnavailable, "stub checkout unavailable")
		return
	}
	if err := a.CheckoutStub.MarkSucceeded(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payment_id": id, "status": "succeeded"})
}
