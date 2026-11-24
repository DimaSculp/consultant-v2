# AIC-9: Studio admin API

## Context

JSON API for studio operators (scenario S11): workspaces, entitlements, keys, usage. No Blade UI.

## Acceptance scenario

- [ ] Studio admin lists workspaces and usage
- [ ] Can adjust entitlement and record/refund charge
- [ ] Can set LLM / bot secrets in studio settings

## Out of scope

Admin HTML UI (frontend track AIC-F5).

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
