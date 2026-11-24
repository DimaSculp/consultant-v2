package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/754studio/consultant-v2/internal/install"
	"github.com/754studio/consultant-v2/internal/library"
	"github.com/google/uuid"
)

type createSiteRequest struct {
	Name  string `json:"name"`
	Title string `json:"title"`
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
	siteID, err := install.CreateSite(r.Context(), a.DB, member.WorkspaceID, req.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	key := "ik_" + uuid.NewString()
	rec := install.Record{
		Key: key, WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: req.Title,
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
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"site_id": siteID, "install_key": key, "title": req.Title,
	})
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
	var req ingestTextRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	doc, err := a.Library.IngestText(r.Context(), library.IngestFileInput{
		WorkspaceID: member.WorkspaceID, SiteID: siteID, Title: req.Title, Content: req.Content,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"document_id": doc.ID, "status": doc.Status,
	})
}
