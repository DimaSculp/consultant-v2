# 754Studio

AI consultant platform rewritten as a new Go product. Install script on a client site stays one line; the backend is this service.

## Stack

- Go HTTP API (`cmd/studio`)
- PostgreSQL + pgvector
- Redis (queues)
- S3-compatible object storage
- OpenAI-compatible LLM gateway

## Run

```bash
cp .env.example .env
go test ./...
go vet ./...
go run ./cmd/studio
```

Health check: `GET /healthz`

## Layout

```text
cmd/studio/main.go
internal/httpapi
internal/workspace
internal/library
internal/dialogue
internal/inquiry
internal/allowance
internal/billing
internal/notify
internal/llm
internal/store
```

## Process

- Issue IDs: `AIC-<n>`
- Branch: `feature/AIC-<n>-short-slug`
- One issue → one branch → one pull request
- Frontend (landing, cabinet, admin, install.js) is a later track

Do not reuse the old brand name, old table names, or old public URLs from the previous Laravel product.
