# AIC-6: Public install API

## Context

Replace old `/widget/{key}/*` with `/v1/installs/{installKey}/*` (scenarios S5–S8).

## Acceptance scenario

- [ ] Config, turn, inquiry, transcription endpoints work with allow-listed Origin
- [ ] Non-allow-listed origin is rejected
- [ ] Rate limit applies per install key + IP

## Out of scope

`install.js` frontend; cabinet UI.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
