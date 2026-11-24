# AIC-4: Library ingest and retrieval

## Context

Knowledge upload/index/search (scenarios S2–S3). Packages: `internal/library`, queue worker.

## Acceptance scenario

- [ ] Owner uploads file or URL for a site
- [ ] Async job chunks, embeds, stores passages
- [ ] Query returns top passages for a question

## Out of scope

Dialogue LLM reply; frontend uploader.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
