# Shared Telegram webhook: WHO'S CHAT + NO ALIBI

## Runtime architecture

- One Telegram bot token is used by both products.
- Telegram has exactly one public webhook: WHO'S CHAT `/telegram/webhook`.
- WHO'S CHAT validates Telegram's secret-token header, processes its own Business-account archive events, then forwards the original update JSON to NO ALIBI over the private Docker network.
- NO ALIBI exposes an authenticated internal receiver at `/internal/telegram/update`. It creates a bot API client for sending messages and notifications, but it does not call `setWebhook` and does not start long polling.
- The shared secret header is `X-NO-ALIBI-Webhook-Secret`; it must match `NOALIBI_WEBHOOK_SECRET` in both services.
- The public webhook subscribes to messages, callback queries, Business connections, new/edited Business messages, and deleted Business messages.

## Database isolation

- WHO'S CHAT uses `DATABASE_URL` and the `whoschat` PostgreSQL service/volume.
- NO ALIBI uses `NOALIBI_DATABASE_URL` and the separate `spybot` PostgreSQL service/volume.
- The NO ALIBI store's generic table names therefore cannot collide with WHO'S CHAT tables.
- Do not point both services at the same database.

## Protected NO ALIBI source

The following files remain protected and must not be edited as part of the integration:
- `noalibi/NoAlibi-main/commands.go`
- `noalibi/NoAlibi-main/handler.go`
- `noalibi/NoAlibi-main/notify.go`
- `noalibi/NoAlibi-main/telegram-files.go`

The original message edit/delete handlers, media archiving, and reply-gated protected/disappearing photo/video logic remain in place. Integration wiring is isolated in `main.go` and `internal_webhook.go`.

## Update flow

1. Telegram sends an update once to WHO'S CHAT.
2. WHO'S CHAT verifies the Telegram secret and applies its own event handling.
3. WHO'S CHAT forwards the same raw JSON update to NO ALIBI with the private shared-secret header.
4. NO ALIBI decodes the update using Telegram's official update model and invokes the existing `handleUpdate` function.
5. If NO ALIBI is unavailable, WHO'S CHAT returns an error to Telegram so the update can be retried.

The forwarding receiver is private to the Compose network and also checks the shared secret. Do not publish port 8091 to the host or expose it publicly.

## Setup

1. Copy `.env.example` to `.env`.
2. Set the same Telegram `BOT_TOKEN` for both services.
3. Set a strong random `WEBHOOK_SECRET` for Telegram and a different strong random `NOALIBI_WEBHOOK_SECRET` for the private service-to-service request.
4. Set `ADMIN_TELEGRAM_ID` and `YOUR_USER_ID` to the authorized numeric Telegram user ID.
5. Set strong, distinct PostgreSQL passwords for `POSTGRES_PASSWORD` and `NOALIBI_DB_PASSWORD`.
6. Set `PUBLIC_WEBHOOK_URL` to the public HTTPS URL ending in `/telegram/webhook`, and configure `MINI_APP_URL` / `WEB_PUBLIC_URL`.
7. Start with `docker compose up --build -d`. Compose starts two isolated PostgreSQL services, NO ALIBI's internal receiver, and the public WHO'S CHAT service.
8. Only WHO'S CHAT registers the Telegram webhook. NO ALIBI only sets the four existing bot commands and serves the internal receiver.

## Verification status and limits

CI checks cover both Go projects, PostgreSQL migration idempotency, and tests for the internal webhook authentication and update forwarding. A successful CI run does not replace a live Telegram test.

Before production use, verify with consented test accounts:
- one Business connection update reaches both databases;
- a new message and supported media are archived by the respective services;
- edited and deleted messages preserve the expected history;
- protected/disappearing photo/video handling still follows the existing reply condition;
- the NO ALIBI commands and menu work, including callback-query demo actions;
- the WHO'S CHAT Mini App opens for the administrator;
- stopping sharing prevents further WHO'S CHAT collection.

Do not merge or deploy until these live checks are completed and explicitly approved.
