# Deploy to a test VDS

## On the server

1. Install Docker Engine + Compose plugin.
2. Clone the repo (or pull images from GHCR after CI is wired).
3. Copy env and fill secrets:

```bash
cp .env.example .env
# DATABASE_URL / REDIS_URL can stay compose-internal defaults
# Set PUBLIC_BASE_URL=https://studio-test.example.com
# Add LLM_*, TELEGRAM_*, MAX_*, YOOKASSA_*, TBANK_* as needed
```

4. Start with prod override (no MinIO console port, restart policies):

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d --build
```

5. Point DNS A-record at the VDS IP. Terminate TLS with Caddy or Nginx in front of `:8080`.

## Minimal Caddy example

```
studio-test.example.com {
  reverse_proxy 127.0.0.1:8080
}
```

## Backups

Schedule `pg_dump` of the `studio` database; volumes `pgdata` / `miniodata` are not replaced by this stack’s CI.

## GitHub Actions deploy skeleton

Workflow `.github/workflows/deploy-test.yml` builds/pushes to GHCR and SSHes to the host. Required secrets:

- `HOST` — VDS hostname/IP
- `SSH_KEY` — deploy private key
- `GHCR_TOKEN` — package write/read token (or `GITHUB_TOKEN` with packages scope)

Fill secrets in the GitHub repo settings before enabling auto-deploy on `master`.

CI workflow templates live in `deploy/github-workflows/`. Copy into `.github/workflows/` once a token with the `workflow` scope can push those paths (GitHub OAuth without that scope rejects `.github/workflows` updates).
