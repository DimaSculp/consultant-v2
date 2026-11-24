.PHONY: up down build test smoke logs

up:
	@test -f .env || cp .env.example .env
	docker compose up --build -d

down:
	docker compose down

build:
	docker compose build

test:
	go test ./...
	go vet ./...

smoke: up
	@if command -v bash >/dev/null 2>&1; then bash scripts/smoke.sh; else powershell -File scripts/smoke.ps1; fi

logs:
	docker compose logs -f studio worker
