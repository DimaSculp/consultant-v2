# AIC-2: Store migrations with new table names

## Context

Persistence must use new names from `docs/name-map.md` (`workspaces`, `sites`, `library_*`, …). No old Laravel table names.

## Acceptance scenario

- [ ] Migration runner applies empty-to-base schema with new names only
- [ ] `rg` over SQL/migrations finds no `accounts`, `knowledge_chunks`, `widget_keys`, `leads`

## Out of scope

Business logic; seed of production data; promo tables.

## How to verify

- [ ] `go test ./...`
- [ ] `go vet ./...`
