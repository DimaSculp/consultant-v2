# AIC-1: HTTP scaffold and health

## Context

Empty ConsultantV2 module needs a runnable `cmd/studio`, config from env, and `/healthz`.

## Acceptance scenario

- [ ] `go run ./cmd/studio` listens on `HTTP_ADDR`
- [ ] `GET /healthz` returns JSON with product `754Studio`

## Out of scope

Migrations, auth, library, billing, frontend.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
