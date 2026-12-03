#!/bin/bash
set -euo pipefail
mkdir -p /opt/754studio /root/.ssh
chmod 700 /root/.ssh
if [ ! -f /root/.ssh/754studio_deploy ]; then
  ssh-keygen -t ed25519 -N "" -f /root/.ssh/754studio_deploy -C "754studio-github-deploy"
fi
PUB=$(cat /root/.ssh/754studio_deploy.pub)
grep -qxF "$PUB" /root/.ssh/authorized_keys 2>/dev/null || echo "$PUB" >> /root/.ssh/authorized_keys
chmod 600 /root/.ssh/authorized_keys /root/.ssh/754studio_deploy
echo "===PUBLIC==="
cat /root/.ssh/754studio_deploy.pub
echo "===PRIVATE==="
cat /root/.ssh/754studio_deploy
