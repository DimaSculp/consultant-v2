# GitHub Secrets checklist

Add these secrets in **both** repos:
- https://github.com/DimaSculp/consultant-v2/settings/secrets/actions
- https://github.com/DimaSculp/754studio-web/settings/secrets/actions

| Name | Value |
|---|---|
| `DEPLOY_HOST` | `46.149.68.193` |
| `DEPLOY_USER` | `root` |
| `DEPLOY_SSH_KEY` | contents of private key (see local temp file from bootstrap) |
| `GHCR_USER` | `DimaSculp` |
| `GHCR_TOKEN` | GitHub PAT with `read:packages` + `write:packages` |

Optional (frontend only): `NEXT_PUBLIC_INSTALL_KEY`

## After secrets
1. Merge/push to `main` in each repo
2. Actions → "Build & deploy prod" runs
3. Site: http://46.149.68.193:3000
4. API: http://46.149.68.193:8080/healthz

pyjob keeps ports 80/443 untouched.
