CREATE TABLE IF NOT EXISTS business_accounts (
 id BIGSERIAL PRIMARY KEY,
 connection_id TEXT NOT NULL UNIQUE,
 owner_user_id BIGINT NOT NULL,
 owner_username TEXT NOT NULL DEFAULT '',
 owner_first_name TEXT NOT NULL DEFAULT '',
 is_enabled BOOLEAN NOT NULL DEFAULT FALSE,
 can_read_messages BOOLEAN NOT NULL DEFAULT FALSE,
 can_reply BOOLEAN NOT NULL DEFAULT FALSE,
 sharing_enabled BOOLEAN NOT NULL DEFAULT FALSE,
 connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS chats (
 id BIGSERIAL PRIMARY KEY,
 account_id BIGINT NOT NULL REFERENCES business_accounts(id) ON DELETE CASCADE,
 telegram_chat_id BIGINT NOT NULL,
 chat_type TEXT NOT NULL DEFAULT '',
 title TEXT NOT NULL DEFAULT '',
 username TEXT NOT NULL DEFAULT '',
 last_message_text TEXT NOT NULL DEFAULT '',
 last_message_at TIMESTAMPTZ,
 UNIQUE(account_id, telegram_chat_id)
);
CREATE TABLE IF NOT EXISTS messages (
 id BIGSERIAL PRIMARY KEY,
 account_id BIGINT NOT NULL REFERENCES business_accounts(id) ON DELETE CASCADE,
 chat_id BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
 telegram_message_id BIGINT NOT NULL,
 sender_user_id BIGINT,
 sender_name TEXT NOT NULL DEFAULT '',
 direction TEXT NOT NULL DEFAULT 'incoming',
 text TEXT NOT NULL DEFAULT '',
 media_kind TEXT NOT NULL DEFAULT '',
 media_file_id TEXT NOT NULL DEFAULT '',
 sent_at TIMESTAMPTZ NOT NULL,
 edited_at TIMESTAMPTZ,
 is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
 UNIQUE(account_id, chat_id, telegram_message_id)
);
CREATE INDEX IF NOT EXISTS idx_chats_account_last ON chats(account_id,last_message_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_chat_sent ON messages(chat_id,sent_at);
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_file_name TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_mime_type TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_is_animated BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS is_deleted BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS message_revisions (
 id BIGSERIAL PRIMARY KEY,
 account_id BIGINT NOT NULL REFERENCES business_accounts(id) ON DELETE CASCADE,
 chat_id BIGINT NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
 telegram_message_id BIGINT NOT NULL,
 sender_name TEXT NOT NULL DEFAULT '',
 direction TEXT NOT NULL DEFAULT 'incoming',
 text TEXT NOT NULL DEFAULT '',
 media_kind TEXT NOT NULL DEFAULT '',
 media_file_id TEXT NOT NULL DEFAULT '',
 media_file_name TEXT NOT NULL DEFAULT '',
 media_mime_type TEXT NOT NULL DEFAULT '',
 media_is_animated BOOLEAN NOT NULL DEFAULT FALSE,
 sent_at TIMESTAMPTZ NOT NULL,
 captured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 event_type TEXT NOT NULL DEFAULT 'edited'
);
CREATE INDEX IF NOT EXISTS idx_message_revisions_message ON message_revisions(account_id,chat_id,telegram_message_id,captured_at);

-- Keep a private copy of media bytes so deleted Telegram files remain viewable.
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_bytes BYTEA;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_captured_at TIMESTAMPTZ;
ALTER TABLE message_revisions ADD COLUMN IF NOT EXISTS media_bytes BYTEA;

ALTER TABLE messages ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
