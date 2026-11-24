# AIC-8: Billing tiers and charge callbacks

## Context

Tiers, trial, YooKassa + T-Bank callbacks, refund (scenarios S9–S10). Package: `internal/billing`.

## Acceptance scenario

- [ ] Checkout creates charge and returns provider URL
- [ ] `POST /v1/charges/callbacks/kassa` and `.../tbank` activate entitlement
- [ ] Studio refund path marks charge refunded

## Out of scope

Promo DTW/Dubai; PDF invoice polish; UI.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
