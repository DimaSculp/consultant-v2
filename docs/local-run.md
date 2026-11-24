# Local run (Docker)

## Prerequisites

- Docker + Docker Compose
- Optional: LLM API key (₽ gateway OK), Telegram/MAX/SMTP/billing keys

## Start

```bash
cp .env.example .env
# edit .env — at least LLM_API_KEY + LLM_BASE_URL for live chat
docker compose up --build -d
curl -s http://localhost:8080/healthz
# Swagger UI: http://localhost:8080/docs
```


Without `LLM_API_KEY` the stack still starts; chat uses a fake model and embeddings use a hash embedder.

## Smoke

```bash
bash scripts/smoke.sh
# or: make smoke
```

Flow: register → create site/install → ingest text → wait for worker index → turn → inquiry.

## Useful services

| Service | URL |
|---------|-----|
| API | http://localhost:8080 |
| Postgres | localhost:5432 (`studio`/`studio`) |
| Redis | localhost:6379 |
| MinIO (optional) | `docker compose --profile s3 up -d` → :9000 / console :9001 |

Text ingest stores content in Postgres; MinIO is optional for future file uploads.

## LLM key

In `.env`:

```
LLM_BASE_URL=https://your-gateway.example/v1
LLM_API_KEY=sk-...
LLM_CHAT_MODEL=gpt-5.6-luna
LLM_EMBED_MODEL=text-embedding-3-small
```

Restart studio/worker after changing LLM env:

```bash
docker compose up -d --force-recreate studio worker
```
