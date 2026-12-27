# NO ALIBI compatibility plan for WHO'S CHAT

## Non-negotiable source preservation
- The supplied NO ALIBI project is treated as a read-only reference.
- Do not edit, rename, reformat, or delete any original NO ALIBI source file.
- Any compatibility code belongs in WHO'S CHAT only.
- The public Telegram bot remains a single bot token and a single webhook receiver.

## Product behavior
WHO'S CHAT remains the Mini App for the administrator to inspect up to three voluntarily connected Telegram Business accounts. NO ALIBI-style archive behavior is added to the same bot backend.

Required archive events:
- New Business messages and supported media snapshots.
- Edited messages, preserving the prior text/caption/media metadata as a revision.
- Deleted Business messages, marking the previously stored snapshot as deleted without erasing its content.
- Stickers, including static, animated and video sticker metadata.
- Photos, videos, video notes, animations/GIFs, voice, audio and documents.
- Disappearing photo/video backup only under the original NO ALIBI reply-to-media condition and only when Telegram actually exposes the media to the bot.

## Bot menu contract
Keep the NO ALIBI main menu wording and two primary actions:
1. Подключить — opens Telegram Business chat automation settings.
2. Как работает бот — explains the archive workflow.

The Mini App is a separate Web App surface launched from the bot's configured Telegram Mini App menu/button; it must not replace or rename the two existing primary NO ALIBI actions. Admin-only archive browsing remains inside WHO'S CHAT Mini App.

## Single-token update routing
Telegram updates must be received once by WHO'S CHAT's webhook. The webhook dispatcher then invokes:
1. WHO'S CHAT account/chat archive processing.
2. The WHO'S CHAT-side NO ALIBI compatibility processor.

Do not run a second getUpdates poller with the same bot token. Do not configure a second webhook for the same bot token.

## Data model requirements before enabling the compatibility processor
The current WHO'S CHAT schema stores a single current message row. It must be extended with a revision/event table and deletion state so edits/deletions preserve the last known content. Each record must be scoped by business connection/account and Telegram chat/message IDs. Store media metadata and bytes (or a retrievable Telegram file reference with bounded backfill) without mixing the three account owners.

## Access and privacy
- Only the configured administrator can open the Mini App.
- A Business account owner must explicitly opt in to sharing.
- /stop_share or a disabled Business connection stops future collection immediately.
- Never attempt to restore messages or media Telegram did not deliver or that the bot did not previously save.
- No archive contents are exposed to other connected account owners.

## Verification gate
Do not claim this integration is complete until:
- Go build/tests pass in CI.
- Database migration is tested against an existing database.
- One webhook update is processed once by both WHO'S CHAT and the compatibility processor.
- Edit/delete/reply-to-disappearing-media cases are verified using consented test accounts.
- The existing two-action bot menu and Mini App launch are tested in Telegram.