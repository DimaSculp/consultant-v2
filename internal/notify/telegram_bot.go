package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type TelegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

// ProcessTelegramUpdate handles one Bot API update (webhook or poll).
func ProcessTelegramUpdate(ctx context.Context, codes *LinkCodeStore, db *sql.DB, token string, upd TelegramUpdate) error {
	if upd.Message == nil || codes == nil || db == nil {
		return nil
	}
	text := strings.TrimSpace(upd.Message.Text)
	code := extractBotStartCode(text)
	if code == "" {
		return nil
	}
	chatID := strconv.FormatInt(upd.Message.Chat.ID, 10)
	wsID, err := codes.Consume(ctx, code, "telegram")
	if err != nil {
		_ = sendTelegramText(ctx, token, chatID, "Код недействителен или уже использован. Запросите новый код.")
		return err
	}
	if err := BindChatID(ctx, db, wsID, "telegram_chat_id", chatID); err != nil {
		return err
	}
	slog.Info("telegram chat bound", "workspace_id", wsID, "chat_id", chatID)
	return sendTelegramText(ctx, token, chatID, "Готово! Заявки с сайта будут приходить в этот чат.")
}

func extractBotStartCode(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	if strings.EqualFold(fields[0], "/start") && len(fields) > 1 {
		return strings.ToUpper(fields[1])
	}
	return ""
}

func sendTelegramText(ctx context.Context, token, chatID, text string) error {
	if token == "" || chatID == "" {
		return fmt.Errorf("telegram: missing token or chat_id")
	}
	form := url.Values{}
	form.Set("chat_id", chatID)
	form.Set("text", text)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.telegram.org/bot"+token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("telegram status %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

// StartTelegramPoller long-polls getUpdates (for local docker without public webhook URL).
func StartTelegramPoller(ctx context.Context, token string, codes *LinkCodeStore, db *sql.DB) {
	if token == "" || codes == nil || db == nil {
		return
	}
	go func() {
		// Drop webhook so getUpdates works locally.
		_, _ = http.Get("https://api.telegram.org/bot" + token + "/deleteWebhook")
		offset := int64(0)
		client := &http.Client{Timeout: 40 * time.Second}
		slog.Info("telegram poller started")
		for {
			select {
			case <-ctx.Done():
				slog.Info("telegram poller stopped")
				return
			default:
			}
			u := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?timeout=25&offset=%d", token, offset)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if err != nil {
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Warn("telegram getUpdates", "err", err)
				time.Sleep(3 * time.Second)
				continue
			}
			var out struct {
				OK     bool             `json:"ok"`
				Result []TelegramUpdate `json:"result"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&out)
			_ = resp.Body.Close()
			for _, upd := range out.Result {
				if upd.UpdateID >= offset {
					offset = upd.UpdateID + 1
				}
				if err := ProcessTelegramUpdate(ctx, codes, db, token, upd); err != nil {
					slog.Warn("telegram update", "err", err, "update_id", upd.UpdateID)
				}
			}
		}
	}()
}
