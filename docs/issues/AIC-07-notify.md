# AIC-7: Inquiry notifications

## Context

Email, Telegram, MAX, CRM webhook on new inquiry (scenario S7). Package: `internal/notify`.

## Acceptance scenario

- [ ] Creating an inquiry enqueues notify job
- [ ] Each configured channel is attempted
- [ ] MAX link codes work without exposing bot token to clients

## Out of scope

Frontend notification settings page (API only).

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
