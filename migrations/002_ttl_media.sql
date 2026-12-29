CREATE TABLE IF NOT EXISTS ttl_media_events (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES business_accounts(id) ON DELETE CASCADE,
    owner_user_id BIGINT NOT NULL,
    chat_id BIGINT NOT NULL,
    telegram_message_id BIGINT NOT NULL,
    media_kind TEXT NOT NULL CHECK (media_kind IN ('photo', 'video')),
    media_file_id TEXT NOT NULL DEFAULT '',
    ttl_seconds INTEGER NOT NULL CHECK (ttl_seconds > 0),
    media_bytes BYTEA,
    mime_type TEXT NOT NULL DEFAULT '',
    file_size BIGINT NOT NULL DEFAULT 0,
    sent_at TIMESTAMPTZ NOT NULL,
    stored_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(account_id, chat_id, telegram_message_id)
);

CREATE INDEX IF NOT EXISTS idx_ttl_media_account_sent
ON ttl_media_events(account_id, sent_at DESC);
