# AIC-5: Dialogue engine and allowance

## Context

Prompt assembly + grounded reply + quota (scenarios S4, S6). Packages: `internal/dialogue`, `internal/allowance`, `internal/llm`.

## Acceptance scenario

- [ ] Test turn uses site persona + retrieved passages
- [ ] If no useful passage, reply asks for contact (no invention)
- [ ] Exhausted allowance does not call LLM and offers inquiry

## Out of scope

Public install HTTP; notify channels; UI.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
