package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/754studio/consultant-v2/internal/billing"
	"github.com/754studio/consultant-v2/internal/install"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/754studio/consultant-v2/internal/notify"
	"github.com/754studio/consultant-v2/internal/workspace"
	"github.com/google/uuid"
)

type createSiteRequest struct {
	Name           string   `json:"name"`
	Title          string   `json:"title"`
	AllowedOrigins []string `json:"allowed_origins"`
}

func (a *API) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	var req createSiteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Name == "" {
		req.Name = "Site"
	}
	if req.Title == "" {
		req.Title = "Консультант"
	}
	origins := req.AllowedOrigins
	if len(origins) == 0 {
		origins = defaultCabinetOrigins()
	}
	siteID, err := install.CreateSite(r.Context(), a.DB, member.WorkspaceID, req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	key := "ik_" + uuid.NewString()
	rec := install.Record{
		Key: key, WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: req.Title,
		AllowedOrigin: origins,
	}
	if a.InstallSQL != nil {
		if err := a.InstallSQL.Put(r.Context(), rec); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if a.Installs != nil {
		a.Installs.Put(InstallRecord{
			Key: key, WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: req.Title,
			AllowedOrigin: origins,
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"site_id":         siteID,
		"install_key":     key,
		"name":            req.Name,
		"title":           req.Title,
		"allowed_origins": origins,
	})
}

func (a *API) handleListSites(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.InstallSQL == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	sites, err := a.InstallSQL.ListSites(r.Context(), member.WorkspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if sites == nil {
		sites = []install.SiteSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

func (a *API) handleGetSite(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.InstallSQL == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	site, err := a.InstallSQL.GetSite(r.Context(), member.WorkspaceID, r.PathValue("siteID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	writeJSON(w, http.StatusOK, site)
}

type updateSiteRequest struct {
	Name           string   `json:"name"`
	Title          string   `json:"title"`
	AllowedOrigins []string `json:"allowed_origins"`
	SystemPrompt   *string  `json:"system_prompt"`
	Tone           *string  `json:"tone"`
	TargetAction   *string  `json:"target_action"`
}

func (a *API) handleUpdateSite(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.InstallSQL == nil || a.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	siteID := r.PathValue("siteID")
	var req updateSiteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	cur, err := a.InstallSQL.GetSite(r.Context(), member.WorkspaceID, siteID)
	if err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	title := req.Title
	if title == "" {
		title = cur.Title
	}
	origins := req.AllowedOrigins
	if origins == nil {
		origins = cur.AllowedOrigins
	}
	if err := a.InstallSQL.UpdateSiteConfig(r.Context(), member.WorkspaceID, siteID, title, origins); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != "" {
		_, _ = a.DB.ExecContext(r.Context(), `
			UPDATE sites SET name = $3, updated_at = now()
			WHERE id = $1::uuid AND workspace_id = $2::uuid`, siteID, member.WorkspaceID, req.Name)
	}
	if req.SystemPrompt != nil || req.Tone != nil || req.TargetAction != nil {
		curFull, _ := a.InstallSQL.GetSite(r.Context(), member.WorkspaceID, siteID)
		prompt, tone, action := curFull.SystemPrompt, curFull.Tone, curFull.TargetAction
		if req.SystemPrompt != nil {
			prompt = *req.SystemPrompt
		}
		if req.Tone != nil {
			tone = *req.Tone
		}
		if req.TargetAction != nil {
			action = *req.TargetAction
		}
		if err := a.InstallSQL.UpdatePersona(r.Context(), member.WorkspaceID, siteID, prompt, tone, action); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	site, _ := a.InstallSQL.GetSite(r.Context(), member.WorkspaceID, siteID)
	writeJSON(w, http.StatusOK, site)
}

type ingestTextRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func (a *API) handleIngestText(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Library == nil {
		writeError(w, http.StatusServiceUnavailable, "library unavailable")
		return
	}
	siteID := r.PathValue("siteID")
	if err := a.ensureSiteOwned(r, member, siteID); err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	var req ingestTextRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, http.StatusBadRequest, "content required")
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "knowledge.md"
	}
	doc, err := a.Library.IngestText(r.Context(), library.IngestFileInput{
		WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: req.Title, Content: req.Content,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"document_id": doc.ID, "status": doc.Status, "title": doc.Title,
	})
}

// handleIngestMarkdown — удобный алиас: JSON или raw text/markdown body.
func (a *API) handleIngestMarkdown(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Library == nil {
		writeError(w, http.StatusServiceUnavailable, "library unavailable")
		return
	}
	siteID := r.PathValue("siteID")
	if err := a.ensureSiteOwned(r, member, siteID); err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	title := strings.TrimSpace(r.URL.Query().Get("title"))
	var content string

	switch {
	case strings.Contains(ct, "application/json"):
		var req ingestTextRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid json")
			return
		}
		content = req.Content
		if title == "" {
			title = req.Title
		}
	default:
		b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "read body failed")
			return
		}
		content = string(b)
	}
	if strings.TrimSpace(content) == "" {
		writeError(w, http.StatusBadRequest, "content required")
		return
	}
	if title == "" {
		title = "knowledge.md"
	}
	if !strings.HasSuffix(strings.ToLower(title), ".md") {
		title += ".md"
	}
	doc, err := a.Library.IngestText(r.Context(), library.IngestFileInput{
		WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: title, Content: content,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"document_id": doc.ID, "status": doc.Status, "title": doc.Title,
	})
}

func (a *API) handleListLibrary(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Library == nil {
		writeError(w, http.StatusServiceUnavailable, "library unavailable")
		return
	}
	siteID := r.PathValue("siteID")
	if err := a.ensureSiteOwned(r, member, siteID); err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	docs, err := a.Library.ListDocuments(r.Context(), member.WorkspaceID, siteID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type docOut struct {
		ID        string `json:"document_id"`
		Title     string `json:"title"`
		Status    string `json:"status"`
		ErrorText string `json:"error_text,omitempty"`
		BodyText  string `json:"body_text,omitempty"`
		CreatedAt string `json:"created_at"`
	}
	out := make([]docOut, 0, len(docs))
	for _, d := range docs {
		out = append(out, docOut{
			ID: d.ID, Title: d.Title, Status: d.Status, ErrorText: d.ErrorText,
			BodyText: d.BodyText, CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": out})
}

func (a *API) handleDeleteLibraryDoc(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Library == nil {
		writeError(w, http.StatusServiceUnavailable, "library unavailable")
		return
	}
	siteID := r.PathValue("siteID")
	docID := r.PathValue("documentID")
	if err := a.ensureSiteOwned(r, member, siteID); err != nil {
		writeError(w, http.StatusNotFound, "site not found")
		return
	}
	if err := a.Library.DeleteDocument(r.Context(), member.WorkspaceID, siteID, docID); err != nil {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleSubscription(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.Workspace == nil || a.Workspace.Repo == nil {
		writeError(w, http.StatusServiceUnavailable, "workspace unavailable")
		return
	}
	ent, err := a.Workspace.Repo.GetEntitlement(r.Context(), member.WorkspaceID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"workspace_id":     member.WorkspaceID,
			"status":           "none",
			"tier_code":        "",
			"has_subscription": false,
		})
		return
	}
	tier := tierByCode(ent.TierCode)
	used, limit := 0, tier.MonthlyReplies
	if a.Allowance != nil {
		used, limit = a.Allowance.Usage(member.WorkspaceID)
	}
	remaining := limit - used
	if remaining < 0 {
		remaining = 0
	}
	sitesCount := 0
	if a.InstallSQL != nil {
		if sites, err := a.InstallSQL.ListSites(r.Context(), member.WorkspaceID); err == nil {
			sitesCount = len(sites)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id":       member.WorkspaceID,
		"has_subscription":   true,
		"status":             ent.Status,
		"tier_code":          ent.TierCode,
		"tier_name":          tierDisplayName(ent.TierCode),
		"price_rub":          tier.PriceRub,
		"trial_ends_at":      ent.TrialEndsAt.UTC().Format(time.RFC3339),
		"current_period_end": ent.CurrentPeriodEnd.UTC().Format(time.RFC3339),
		"sites_limit":        tier.SitesLimit,
		"sites_used":         sitesCount,
		"replies_limit":      limit,
		"replies_used":       used,
		"replies_remaining":  remaining,
		"balance": map[string]any{
			"replies_remaining": remaining,
			"replies_used":      used,
			"replies_limit":     limit,
			"unit":              "replies",
		},
	})
}

func (a *API) handleUsage(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	used, limit := 0, 500
	if a.Allowance != nil {
		used, limit = a.Allowance.Usage(member.WorkspaceID)
	}
	remaining := limit - used
	if remaining < 0 {
		remaining = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id":      member.WorkspaceID,
		"replies_used":      used,
		"replies_limit":     limit,
		"replies_remaining": remaining,
		"balance":           remaining,
		"unit":              "replies",
	})
}

func (a *API) handlePublicTiers(w http.ResponseWriter, r *http.Request) {
	type tierOut struct {
		Code           string `json:"code"`
		Name           string `json:"name"`
		PriceRub       int    `json:"price_rub"`
		MonthlyReplies int    `json:"monthly_replies"`
		SitesLimit     int    `json:"sites_limit"`
		VoiceMinutes   int    `json:"voice_minutes"`
	}
	out := make([]tierOut, 0, len(billing.DefaultTiers))
	for _, t := range billing.DefaultTiers {
		out = append(out, tierOut{
			Code: t.Code, Name: tierDisplayName(t.Code), PriceRub: t.PriceRub,
			MonthlyReplies: t.MonthlyReplies, SitesLimit: t.SitesLimit, VoiceMinutes: t.VoiceMinutes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tiers": out})
}

func (a *API) handleNotifyGet(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	var raw string
	if err := a.DB.QueryRowContext(r.Context(), `
		SELECT notify::text FROM workspaces WHERE id = $1::uuid`, member.WorkspaceID).Scan(&raw); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var wn notify.WorkspaceNotify
	_ = json.Unmarshal([]byte(raw), &wn)
	writeJSON(w, http.StatusOK, map[string]any{
		"email":              wn.Email,
		"telegram_chat_id":   wn.TelegramChatID,
		"telegram_connected": wn.TelegramChatID != "",
		"max_chat_id":        wn.MaxChatID,
		"max_connected":      wn.MaxChatID != "",
	})
}

type notifyPutRequest struct {
	Email          *string `json:"email"`
	TelegramChatID *string `json:"telegram_chat_id"`
	MaxChatID      *string `json:"max_chat_id"`
}

func (a *API) handleNotifyPut(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	var req notifyPutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var raw string
	_ = a.DB.QueryRowContext(r.Context(), `
		SELECT notify::text FROM workspaces WHERE id = $1::uuid`, member.WorkspaceID).Scan(&raw)
	var wn notify.WorkspaceNotify
	_ = json.Unmarshal([]byte(raw), &wn)
	if req.Email != nil {
		wn.Email = strings.TrimSpace(*req.Email)
	}
	if req.TelegramChatID != nil {
		wn.TelegramChatID = strings.TrimSpace(*req.TelegramChatID)
	}
	if req.MaxChatID != nil {
		wn.MaxChatID = strings.TrimSpace(*req.MaxChatID)
	}
	b, _ := json.Marshal(wn)
	if _, err := a.DB.ExecContext(r.Context(), `
		UPDATE workspaces SET notify = $2::jsonb, updated_at = now() WHERE id = $1::uuid`,
		member.WorkspaceID, string(b)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":              wn.Email,
		"telegram_chat_id":   wn.TelegramChatID,
		"telegram_connected": wn.TelegramChatID != "",
		"max_chat_id":        wn.MaxChatID,
		"max_connected":      wn.MaxChatID != "",
	})
}

func (a *API) ensureSiteOwned(r *http.Request, member workspace.Member, siteID string) error {
	if a.InstallSQL == nil {
		return errors.New("unavailable")
	}
	_, err := a.InstallSQL.GetSite(r.Context(), member.WorkspaceID, siteID)
	return err
}

func defaultCabinetOrigins() []string {
	origins := []string{
		"http://localhost:3000",
		"http://127.0.0.1:3000",
	}
	extra := os.Getenv("CORS_ALLOWED_ORIGINS")
	if extra == "" {
		extra = os.Getenv("PUBLIC_FRONTEND_ORIGINS")
	}
	for _, o := range strings.Split(extra, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		dup := false
		for _, existing := range origins {
			if strings.EqualFold(existing, o) {
				dup = true
				break
			}
		}
		if !dup {
			origins = append(origins, o)
		}
	}
	return origins
}

func tierByCode(code string) billing.Tier {
	for _, t := range billing.DefaultTiers {
		if t.Code == code {
			return t
		}
	}
	return billing.Tier{Code: code, MonthlyReplies: 500, SitesLimit: 1}
}

func tierDisplayName(code string) string {
	switch code {
	case "start":
		return "Старт"
	case "business":
		return "Бизнес"
	case "studio":
		return "Про"
	default:
		return code
	}
}
