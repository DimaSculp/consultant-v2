package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/754studio/consultant-v2/internal/notify"
)

type linkCodeRequest struct {
	Channel string `json:"channel"`
}

func (a *API) handleCreateLinkCode(w http.ResponseWriter, r *http.Request) {
	member, err := a.memberFromRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.LinkCodes == nil {
		writeError(w, http.StatusServiceUnavailable, "link codes unavailable")
		return
	}
	var req linkCodeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Channel == "" {
		req.Channel = "telegram"
	}
	req.Channel = strings.ToLower(strings.TrimSpace(req.Channel))
	switch req.Channel {
	case "telegram", "max":
	default:
		writeError(w, http.StatusBadRequest, "channel must be telegram or max")
		return
	}
	code, err := a.LinkCodes.Create(r.Context(), member.WorkspaceID, req.Channel, 30*time.Minute)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "channel": req.Channel, "expires_in_sec": 1800})
}

type maxWebhookBody struct {
	Message *struct {
		Text   string `json:"text"`
		ChatID any    `json:"chat_id"`
		Sender *struct {
			UserID any `json:"user_id"`
		} `json:"sender"`
	} `json:"message"`
	UpdateType string `json:"update_type"`
}

func (a *API) handleTelegramWebhook(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil || a.LinkCodes == nil {
		writeError(w, http.StatusServiceUnavailable, "notify unavailable")
		return
	}
	var upd notify.TelegramUpdate
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := notify.ProcessTelegramUpdate(r.Context(), a.LinkCodes, a.DB, a.TelegramToken, upd); err != nil {
		// Still 200 so Telegram does not retry forever on bad codes.
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) handleMaxWebhook(w http.ResponseWriter, r *http.Request) {
	if a.DB == nil || a.LinkCodes == nil {
		writeError(w, http.StatusServiceUnavailable, "notify unavailable")
		return
	}
	var body maxWebhookBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.Message == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	text := strings.TrimSpace(body.Message.Text)
	code := extractStartCode(text)
	if code == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": true})
		return
	}
	wsID, err := a.LinkCodes.Consume(r.Context(), code, "max")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	chatID := anyToString(body.Message.ChatID)
	if chatID == "" && body.Message.Sender != nil {
		chatID = anyToString(body.Message.Sender.UserID)
	}
	if chatID == "" {
		writeError(w, http.StatusBadRequest, "missing chat_id")
		return
	}
	if err := notify.BindChatID(r.Context(), a.DB, wsID, "max_chat_id", chatID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "workspace_id": wsID})
}

func extractStartCode(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	if strings.EqualFold(fields[0], "/start") && len(fields) > 1 {
		return strings.ToUpper(fields[1])
	}
	if len(fields) == 1 && len(fields[0]) == 8 {
		return strings.ToUpper(fields[0])
	}
	return ""
}

func anyToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strings.TrimSuffix(strings.TrimSpace(jsonNumber(x)), ".0")
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func jsonNumber(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}
