package billing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type ProviderClient interface {
	Name() string
	CreatePayment(ctx context.Context, amountRub int, chargeID, description, returnURL string) (providerRef, payURL string, err error)
	Refund(ctx context.Context, providerRef string, amountRub int) error
}

// FakeProvider is used by unit tests (memory billing). Production never registers it.
type FakeProvider struct {
	NameStr string
}

func (f *FakeProvider) Name() string { return f.NameStr }

func (f *FakeProvider) CreatePayment(_ context.Context, _ int, chargeID, _, _ string) (string, string, error) {
	return "ref-" + chargeID, "https://pay.example/" + chargeID, nil
}

func (f *FakeProvider) Refund(_ context.Context, _ string, _ int) error { return nil }

type YooKassaClient struct {
	ShopID string
	Secret string
	HTTP   *http.Client
}

func (y *YooKassaClient) Name() string { return "kassa" }

func (y *YooKassaClient) CreatePayment(ctx context.Context, amountRub int, chargeID, description, returnURL string) (string, string, error) {
	if y.ShopID == "" || y.Secret == "" {
		return "", "", fmt.Errorf("yookassa not configured")
	}
	payload := map[string]any{
		"amount":       map[string]any{"value": fmt.Sprintf("%d.00", amountRub), "currency": "RUB"},
		"capture":      true,
		"description":  description,
		"confirmation": map[string]any{"type": "redirect", "return_url": returnURL},
		"metadata":     map[string]any{"charge_id": chargeID},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.yookassa.ru/v3/payments", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.SetBasicAuth(y.ShopID, y.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotence-Key", chargeID)
	client := y.client()
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("yookassa: %s", string(b))
	}
	var out struct {
		ID           string `json:"id"`
		Confirmation struct {
			ConfirmationURL string `json:"confirmation_url"`
		} `json:"confirmation"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", "", err
	}
	return out.ID, out.Confirmation.ConfirmationURL, nil
}

func (y *YooKassaClient) Refund(ctx context.Context, providerRef string, amountRub int) error {
	payload := map[string]any{
		"payment_id": providerRef,
		"amount":     map[string]any{"value": fmt.Sprintf("%d.00", amountRub), "currency": "RUB"},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.yookassa.ru/v3/refunds", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(y.ShopID, y.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotence-Key", providerRef+"-refund")
	resp, err := y.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("yookassa refund: %s", string(b))
	}
	return nil
}

func (y *YooKassaClient) client() *http.Client {
	if y.HTTP != nil {
		return y.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

type TBankClient struct {
	TerminalKey string
	Password    string
	HTTP        *http.Client
}

func (t *TBankClient) Name() string { return "tbank" }

func (t *TBankClient) CreatePayment(ctx context.Context, amountRub int, chargeID, description, returnURL string) (string, string, error) {
	if t.TerminalKey == "" || t.Password == "" {
		return "", "", fmt.Errorf("tbank not configured")
	}
	amountKopecks := amountRub * 100
	payload := map[string]any{
		"TerminalKey": t.TerminalKey,
		"Amount":      amountKopecks,
		"OrderId":     chargeID,
		"Description": description,
		"SuccessURL":  returnURL,
		"FailURL":     returnURL,
	}
	payload["Token"] = tBankToken(payload, t.Password)
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://securepay.tinkoff.ru/v2/Init", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client().Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out struct {
		Success   bool   `json:"Success"`
		PaymentID string `json:"PaymentId"`
		PaymentURL string `json:"PaymentURL"`
		Message   string `json:"Message"`
	}
	_ = json.Unmarshal(b, &out)
	if !out.Success {
		return "", "", fmt.Errorf("tbank: %s", firstNonEmpty(out.Message, string(b)))
	}
	return out.PaymentID, out.PaymentURL, nil
}

func (t *TBankClient) Refund(ctx context.Context, providerRef string, amountRub int) error {
	payload := map[string]any{
		"TerminalKey": t.TerminalKey,
		"PaymentId":   providerRef,
		"Amount":      amountRub * 100,
	}
	payload["Token"] = tBankToken(payload, t.Password)
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://securepay.tinkoff.ru/v2/Cancel", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("tbank refund: %s", string(b))
	}
	return nil
}

func (t *TBankClient) client() *http.Client {
	if t.HTTP != nil {
		return t.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func tBankToken(values map[string]any, password string) string {
	flat := map[string]string{"Password": password}
	for k, v := range values {
		switch x := v.(type) {
		case string:
			flat[k] = x
		case int:
			flat[k] = fmt.Sprintf("%d", x)
		case bool:
			flat[k] = fmt.Sprintf("%t", x)
		}
	}
	keys := make([]string, 0, len(flat))
	for k := range flat {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(flat[k])
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func VerifyTBankToken(values map[string]any, password, got string) bool {
	delete(values, "Token")
	return tBankToken(values, password) == got
}
