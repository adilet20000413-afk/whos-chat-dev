#!/bin/sh
set -eu
: "${BOT_TOKEN:?Set BOT_TOKEN}"
: "${ADMIN_TELEGRAM_ID:?Set ADMIN_TELEGRAM_ID}"
: "${MINI_APP_URL:?Set MINI_APP_URL to your public HTTPS Mini App URL}"
case "$MINI_APP_URL" in https://*) ;; *) echo "MINI_APP_URL must use HTTPS" >&2; exit 1;; esac
curl -fsS -X POST "https://api.telegram.org/bot${BOT_TOKEN}/setChatMenuButton" \
  -H "Content-Type: application/json" \
  -d "{\"chat_id\":$ADMIN_TELEGRAM_ID,\"menu_button\":{\"type\":\"web_app\",\"text\":\"WHO'S CHAT\",\"web_app\":{\"url\":\"$MINI_APP_URL\"}}}"
