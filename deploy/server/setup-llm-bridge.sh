#!/bin/bash
set -euo pipefail
# Allow SSH -R to bind on docker bridge IP (172.17.0.1), not only loopback.
if grep -qE '^#?GatewayPorts' /etc/ssh/sshd_config; then
  sed -i 's/^#\?GatewayPorts.*/GatewayPorts clientspecified/' /etc/ssh/sshd_config
else
  echo 'GatewayPorts clientspecified' >> /etc/ssh/sshd_config
fi
sshd -t
systemctl reload sshd || systemctl reload ssh || true
echo "GatewayPorts=$(sshd -T 2>/dev/null | awk '/^gatewayports/ {print $2}')"

ENV=/opt/754studio/.env
touch "$ENV"
# Point studio at the reverse-tunnel endpoint on docker bridge
if grep -q '^LLM_BASE_URL=' "$ENV"; then
  sed -i 's|^LLM_BASE_URL=.*|LLM_BASE_URL=http://172.17.0.1:8787/v1|' "$ENV"
else
  echo 'LLM_BASE_URL=http://172.17.0.1:8787/v1' >> "$ENV"
fi
# Real OpenAI key stays on the PC bridge; placeholder on VPS is fine
if grep -q '^LLM_API_KEY=' "$ENV"; then
  sed -i 's|^LLM_API_KEY=.*|LLM_API_KEY=bridge|' "$ENV"
else
  echo 'LLM_API_KEY=bridge' >> "$ENV"
fi
grep -E '^LLM_' "$ENV" | sed 's/\(KEY=\).*/\1***/'
