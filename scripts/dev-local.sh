#!/usr/bin/env bash
#
# Весь продукт на своей машине без Telegram: выдуманные люди, отдельная база
# flatmatch_local, а бот пишет в заглушку, а не живым людям.
#
#   Приложение:  http://localhost:5173
#   Чаты бота:   http://localhost:8099
#
# Остановить — Ctrl+C. Начать с пустой базы — scripts/dev-local.sh --fresh
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

export BOT_TOKEN=1:local BOT_USERNAME=flatmatch_local_bot APP_URL=https://flatmatch.local TELEGRAM_API_URL=http://127.0.0.1:8099
export DATABASE_URL='postgres://flatmatch:flatmatch@localhost:5432/flatmatch_local?sslmode=disable'
export PHOTO_DIR="$PWD/api/.data/local-photos" MODERATION_CHAT_ID=-100 BOT_POLLING_ENABLED=true API_ADDR=:8080 LOG_LEVEL=info

for port in 8080 8099 5173; do
  if lsof -ti ":$port" -sTCP:LISTEN >/dev/null; then echo "порт $port занят" >&2; exit 1; fi
done

docker compose up -d --wait postgres
sql() { docker compose exec -T postgres psql -U flatmatch -d postgres -tAc "$1"; }
if [ "${1:-}" = --fresh ]; then
  sql 'DROP DATABASE IF EXISTS flatmatch_local'
  rm -rf "$PHOTO_DIR"
fi
[ "$(sql "SELECT 1 FROM pg_database WHERE datname = 'flatmatch_local'")" = 1 ] || sql 'CREATE DATABASE flatmatch_local'

mkdir -p .dev/bin
(cd api && go build -o ../.dev/bin/ ./cmd/api ./cmd/devtelegram ./cmd/devseed ./cmd/devinitdata)

trap 'kill $(jobs -p) 2>/dev/null' EXIT
.dev/bin/devtelegram &
.dev/bin/devseed
.dev/bin/api >.dev/api.log 2>&1 &

VITE_MOCK_INIT_DATA="$(.dev/bin/devinitdata)" npm --prefix web run dev -- --clearScreen false
