#!/bin/sh
set -eu
: "${VPS_SSH:?set VPS_SSH=user@host}"
: "${VPS_DIR:?set VPS_DIR=/root/zepp-mcp-go}"
BRANCH=$(git rev-parse --abbrev-ref HEAD)
REPO_URL=$(git remote get-url origin)
git push origin "$BRANCH"
ssh "$VPS_SSH" "if [ ! -d '$VPS_DIR/.git' ]; then mkdir -p '$(dirname "$VPS_DIR")' && git clone '$REPO_URL' '$VPS_DIR'; fi"
if [ "${SYNC_ENV:-0}" = "1" ] && [ -f .env ]; then
  scp .env "$VPS_SSH:$VPS_DIR/.env"
  ssh "$VPS_SSH" "chmod 600 '$VPS_DIR/.env'"
fi
ssh "$VPS_SSH" "set -e; cd '$VPS_DIR'; git fetch origin '$BRANCH'; git reset --hard 'origin/$BRANCH'; docker network inspect mcp-edge >/dev/null 2>&1 || docker network create mcp-edge; if docker compose version >/dev/null 2>&1; then docker compose up -d --build; else docker-compose up -d --build; fi"
echo "deployed $BRANCH to $VPS_DIR"
