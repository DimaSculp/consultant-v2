package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"github.com/754studio/consultant-v2/internal/inquiry"
)

type LogChannel struct{}

func (LogChannel) Name() string { return "log" }

func (LogChannel) Send(_ context.Context, workspaceID string, msg string) error {
	slog.Info("notify delivery skipped or no active channels", "workspace_id", workspaceID, "message", msg)
	return nil
}

func FormatInquiryMessage(in inquiry.Inquiry) string {
	return fmt.Sprintf("Новая заявка: %s / %s / %s (сайт %s)", in.Name, in.Phone, in.Email, in.SiteID)
}

type TelegramChannel struct {
	Token  string
	ChatID string
	HTTP   *http.Client
}

func (t *TelegramChannel) Name() string { return "telegram" }

func (t *TelegramChannel) Send(ctx context.Context, _ string, msg string) error {
	if t.Token == "" || t.ChatID == "" {
		return fmt.Errorf("telegram: missing token or chat_id")
	}
	body, _ := json.Marshal(map[string]any{"chat_id": t.ChatID, "text": msg})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.telegram.org/bot"+t.Token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := t.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram status %d", resp.StatusCode)
	}
	return nil
}

type MaxChannel struct {
	Token   string
	ChatID  string
	HTTP    *http.Client
	BaseURL string
}

func (m *MaxChannel) Name() string { return "max" }

func (m *MaxChannel) Send(ctx context.Context, _ string, msg string) error {
	if m.Token == "" || m.ChatID == "" {
		return fmt.Errorf("max: missing token or chat_id")
	}
	base := m.BaseURL
	if base == "" {
		base = "https://botapi.max.ru"
	}
	body, _ := json.Marshal(map[string]any{"chat_id": m.ChatID, "text": msg})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/messages", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.Token)
	client := m.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("max status %d", resp.StatusCode)
	}
	return nil
}

type EmailChannel struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	To       string
}

func (e *EmailChannel) Name() string { return "email" }

func (e *EmailChannel) Send(_ context.Context, _ string, msg string) error {
	if e.Host == "" || e.To == "" || e.From == "" {
		return fmt.Errorf("email: missing smtp config")
	}
	addr := fmt.Sprintf("%s:%d", e.Host, e.Port)
	var auth smtp.Auth
	if e.Username != "" {
		auth = smtp.PlainAuth("", e.Username, e.Password, e.Host)
	}
	subject := "Subject: 754Studio — новая заявка\r\n\r\n"
	return smtp.SendMail(addr, auth, e.From, []string{e.To}, []byte(subject+msg))
}

type WorkspaceNotify struct {
	Email          string `json:"email"`
	TelegramChatID string `json:"telegram_chat_id"`
	MaxChatID      string `json:"max_chat_id"`
}

type SettingsLoader interface {
	GetNotifyJSON(ctx context.Context, workspaceID string) (string, error)
}

type Platform struct {
	TelegramToken string
	MaxToken      string
	MailHost      string
	MailPort      int
	MailUser      string
	MailPass      string
	MailFrom      string
	Settings      SettingsLoader
	HTTP          *http.Client
}

func (p *Platform) NotifyInquiry(ctx context.Context, in inquiry.Inquiry) error {
	raw := "{}"
	if p.Settings != nil {
		if s, err := p.Settings.GetNotifyJSON(ctx, in.WorkspaceID); err == nil {
			raw = s
		}
	}
	var wn WorkspaceNotify
	_ = json.Unmarshal([]byte(raw), &wn)

	var channels []Channel
	if p.TelegramToken != "" && wn.TelegramChatID != "" {
		channels = append(channels, &TelegramChannel{Token: p.TelegramToken, ChatID: wn.TelegramChatID, HTTP: p.HTTP})
	}
	if p.MaxToken != "" && wn.MaxChatID != "" {
		channels = append(channels, &MaxChannel{Token: p.MaxToken, ChatID: wn.MaxChatID, HTTP: p.HTTP})
	}
	to := wn.Email
	if to == "" {
		to = in.Email
	}
	if p.MailHost != "" && to != "" && p.MailFrom != "" {
		channels = append(channels, &EmailChannel{
			Host: p.MailHost, Port: p.MailPort, Username: p.MailUser, Password: p.MailPass,
			From: p.MailFrom, To: to,
		})
	}
	if len(channels) == 0 {
		channels = append(channels, LogChannel{})
	}
	return (&Service{Channels: channels}).NotifyInquiry(ctx, in)
}
