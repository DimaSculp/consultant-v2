package queue

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/754studio/consultant-v2/internal/inquiry"
	"github.com/hibiken/asynq"
)

const (
	TypeIndexDocument = "library:index_document"
	TypeNotifyInquiry = "notify:inquiry"
)

type IndexDocumentPayload struct {
	DocumentID string `json:"document_id"`
}

type NotifyInquiryPayload struct {
	InquiryID   string `json:"inquiry_id"`
	WorkspaceID string `json:"workspace_id"`
	SiteID      string `json:"site_id"`
	Name        string `json:"name"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
}

type Client struct {
	inner *asynq.Client
}

func NewClient(redisURL string) (*Client, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis: %w", err)
	}
	return &Client{inner: asynq.NewClient(opt)}, nil
}

func (c *Client) Close() error { return c.inner.Close() }

func (c *Client) EnqueueIndexDocument(ctx context.Context, documentID string) error {
	b, _ := json.Marshal(IndexDocumentPayload{DocumentID: documentID})
	_, err := c.inner.EnqueueContext(ctx, asynq.NewTask(TypeIndexDocument, b), asynq.MaxRetry(5))
	return err
}

func (c *Client) EnqueueNotifyInquiry(ctx context.Context, in inquiry.Inquiry) error {
	b, _ := json.Marshal(NotifyInquiryPayload{
		InquiryID: in.ID, WorkspaceID: in.WorkspaceID, SiteID: in.SiteID,
		Name: in.Name, Phone: in.Phone, Email: in.Email,
	})
	_, err := c.inner.EnqueueContext(ctx, asynq.NewTask(TypeNotifyInquiry, b), asynq.MaxRetry(5))
	return err
}

func NewServer(redisURL string) (*asynq.Server, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}
	return asynq.NewServer(opt, asynq.Config{Concurrency: 4}), nil
}
