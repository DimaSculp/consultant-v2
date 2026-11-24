package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatResult struct {
	Content   string
	Model     string
	TokensIn  int
	TokensOut int
}

type Client struct {
	BaseURL    string
	APIKey     string
	HTTP       *http.Client
	ChatModel  string
	EmbedModel string
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (c *Client) Chat(ctx context.Context, messages []ChatMessage) (ChatResult, error) {
	model := c.ChatModel
	if model == "" {
		model = "gpt-5.6-luna"
	}
	payload := map[string]any{"model": model, "messages": messages}
	var resp struct {
		Model   string `json:"model"`
		Choices []struct {
			Message ChatMessage `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.post(ctx, "/chat/completions", payload, &resp); err != nil {
		return ChatResult{}, err
	}
	if len(resp.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("llm: empty choices")
	}
	return ChatResult{
		Content:   resp.Choices[0].Message.Content,
		Model:     resp.Model,
		TokensIn:  resp.Usage.PromptTokens,
		TokensOut: resp.Usage.CompletionTokens,
	}, nil
}

func (c *Client) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	model := c.EmbedModel
	if model == "" {
		model = "text-embedding-3-small"
	}
	payload := map[string]any{"model": model, "input": inputs}
	var resp struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.post(ctx, "/embeddings", payload, &resp); err != nil {
		return nil, err
	}
	out := make([][]float32, len(resp.Data))
	for i, row := range resp.Data {
		out[i] = row.Embedding
	}
	return out, nil
}

func (c *Client) post(ctx context.Context, path string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	base := strings.TrimRight(c.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("llm: status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// FakeChat returns a fixed grounded/un-grounded reply for tests.
type FakeChat struct {
	Reply string
}

func (f FakeChat) Chat(_ context.Context, _ []ChatMessage) (ChatResult, error) {
	return ChatResult{Content: f.Reply, Model: "fake", TokensIn: 10, TokensOut: 20}, nil
}
