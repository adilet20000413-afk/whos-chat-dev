#!/bin/sh
set -eu
: "${BOT_TOKEN:?Set BOT_TOKEN}"
: "${PUBLIC_WEBHOOK_URL:?Set PUBLIC_WEBHOOK_URL, e.g. https://your-domain/telegram/webhook}"
: "${WEBHOOK_SECRET:?Set WEBHOOK_SECRET}"
curl -fsS -X POST "https://api.telegram.org/bot${BOT_TOKEN}/setWebhook" \
  -H "Content-Type: application/json" \
  -d "{\"url\":\"$PUBLIC_WEBHOOK_URL\",\"secret_token\":\"$WEBHOOK_SECRET\",\"allowed_updates\":[\"message\",\"callback_query\",\"business_connection\",\"business_message\",\"edited_business_message\",\"deleted_business_messages\"]}"
