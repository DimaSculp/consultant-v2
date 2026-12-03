# Prod deploy (46.149.68.193)

## URLs
- Frontend: http://46.149.68.193:3000
- API: http://46.149.68.193:8080
- pyjob keeps **80/443** — we use **3000/8080** only

## One-time server bootstrap
```bash
# swap (required — server has Swap:0)
fallocate -l 1G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
echo '/swapfile none swap sw 0 0' >> /etc/fstab

mkdir -p /opt/754studio
# put docker-compose.yml + .env here
```

## GitHub secrets (both repos)
| Secret | Value |
|---|---|
| `DEPLOY_HOST` | `46.149.68.193` |
| `DEPLOY_USER` | `root` |
| `DEPLOY_SSH_KEY` | private key for deploy |
| `GHCR_USER` | GitHub username |
| `GHCR_TOKEN` | PAT with `read:packages` (or `write:packages`) |

Frontend optional: `NEXT_PUBLIC_INSTALL_KEY`, repo vars `NEXT_PUBLIC_API_BASE_URL` / `NEXT_PUBLIC_SITE_URL`.

## Flow
1. Push/merge to `main` → GitHub Actions builds image on GH runners
2. Image pushed to `ghcr.io/dimasculp/...`
3. SSH to server → `docker compose pull` + `up -d` (only our `studio754_*` containers)
