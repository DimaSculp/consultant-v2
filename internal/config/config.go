package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr       string
	PublicBaseURL  string
	DatabaseURL    string
	RedisURL       string
	S3Endpoint     string
	S3Bucket       string
	S3AccessKey    string
	S3SecretKey    string
	S3PathStyle    bool
	LLMBaseURL     string
	LLMAPIKey      string
	LLMChatModel   string
	LLMEmbedModel  string
	TelegramToken         string
	TelegramDefaultChatID string
	MaxBotToken           string
	MailSMTPHost   string
	MailSMTPPort   int
	MailSMTPUser   string
	MailSMTPPass   string
	MailFrom       string
	YooKassaShopID string
	YooKassaSecret string
	TBankTerminal  string
	TBankPassword  string
}

func Load() Config {
	return Config{
		HTTPAddr:       envOr("HTTP_ADDR", ":8080"),
		PublicBaseURL:  strings.TrimRight(envOr("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		RedisURL:       envOr("REDIS_URL", "redis://localhost:6379/0"),
		S3Endpoint:     os.Getenv("S3_ENDPOINT"),
		S3Bucket:       envOr("S3_BUCKET", "studio"),
		S3AccessKey:    os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:    os.Getenv("S3_SECRET_KEY"),
		S3PathStyle:    envBool("S3_USE_PATH_STYLE", true),
		LLMBaseURL:     os.Getenv("LLM_BASE_URL"),
		LLMAPIKey:      os.Getenv("LLM_API_KEY"),
		LLMChatModel:   envOr("LLM_CHAT_MODEL", "gpt-5.6-luna"),
		LLMEmbedModel:  envOr("LLM_EMBED_MODEL", "text-embedding-3-small"),
		TelegramToken:         os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramDefaultChatID: os.Getenv("TELEGRAM_DEFAULT_CHAT_ID"),
		MaxBotToken:           os.Getenv("MAX_BOT_TOKEN"),
		MailSMTPHost:   os.Getenv("MAIL_SMTP_HOST"),
		MailSMTPPort:   envInt("MAIL_SMTP_PORT", 587),
		MailSMTPUser:   os.Getenv("MAIL_SMTP_USER"),
		MailSMTPPass:   os.Getenv("MAIL_SMTP_PASS"),
		MailFrom:       os.Getenv("MAIL_FROM"),
		YooKassaShopID: os.Getenv("YOOKASSA_SHOP_ID"),
		YooKassaSecret: os.Getenv("YOOKASSA_SECRET_KEY"),
		TBankTerminal:  os.Getenv("TBANK_TERMINAL_KEY"),
		TBankPassword:  os.Getenv("TBANK_PASSWORD"),
	}
}

func (c Config) LLMEnabled() bool {
	return c.LLMBaseURL != "" && c.LLMAPIKey != ""
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
