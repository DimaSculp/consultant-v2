# AIC-3: Workspace auth and isolation

## Context

Owners need register/login/password reset and row isolation by workspace (scenario S1).

## Acceptance scenario

- [ ] Register creates workspace + member + trial entitlement
- [ ] Authenticated requests only see own workspace rows
- [ ] Password reset issues and consumes a token

## Out of scope

UI screens; multi-member invites; studio admin.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
