-- Uni-Steps v2 完成版初期スキーマ（全 10 テーブル / UUID v7 採用）
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- RFC 9562 準拠 UUID v7 生成関数（時系列ソート可能・インデックス断片化防止）
CREATE OR REPLACE FUNCTION uuid_generate_v7() RETURNS UUID AS $$
DECLARE
    unix_ts_ms BYTEA;
    uuid_bytes BYTEA;
BEGIN
    unix_ts_ms = substring(int8send(floor(extract(epoch FROM clock_timestamp()) * 1000)::BIGINT) FROM 3);
    uuid_bytes = unix_ts_ms || gen_random_bytes(10);
    uuid_bytes = set_byte(uuid_bytes, 6, (get_byte(uuid_bytes, 6) & 15) | 112);
    uuid_bytes = set_byte(uuid_bytes, 8, (get_byte(uuid_bytes, 8) & 63) | 128);
    RETURN encode(uuid_bytes, 'hex')::UUID;
END
$$ LANGUAGE plpgsql VOLATILE;

-- 1. ユーザー
CREATE TABLE IF NOT EXISTS users (
    id                   UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    name                 TEXT NOT NULL,
    email                TEXT NOT NULL UNIQUE,
    avatar_url           TEXT NOT NULL DEFAULT '',
    google_access_token  TEXT NOT NULL DEFAULT '',
    google_refresh_token TEXT NOT NULL DEFAULT '',
    google_token_expiry  TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. ログインセッション（Cookie トークンの SHA-256 ハッシュを保存）
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

-- 3. Web Push 購読情報（1ユーザー複数端末対応）
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint   TEXT NOT NULL UNIQUE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user_id ON push_subscriptions(user_id);

-- 4. グループ（部屋）
CREATE TABLE IF NOT EXISTS groups (
    id                        UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    name                      TEXT NOT NULL,
    invite_code               TEXT NOT NULL UNIQUE,
    line_channel_token        TEXT NOT NULL DEFAULT '',
    line_group_id             TEXT NOT NULL DEFAULT '',
    shared_drive_url          TEXT NOT NULL DEFAULT '',
    test_notification_message TEXT NOT NULL DEFAULT '',
    remind_intervals          INT[] NOT NULL DEFAULT ARRAY[1440, 180, 60],
    ai_character              TEXT NOT NULL DEFAULT 'default'
                              CHECK (ai_character IN ('default', 'strict', 'kind', 'cool')),
    summary_morning_time      TEXT NOT NULL DEFAULT '07:00',
    summary_evening_time      TEXT NOT NULL DEFAULT '22:00',
    last_synced_at            TIMESTAMPTZ,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. グループ所属メンバー（オーナー権限も role に一本化）
CREATE TABLE IF NOT EXISTS group_members (
    group_id  UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'member')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_group_members_user_id ON group_members(user_id);

-- 6. 課題（Google Classroom 同期 & 手動登録）
CREATE TABLE IF NOT EXISTS tasks (
    id                  UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    group_id            UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    source              TEXT NOT NULL DEFAULT 'manual'
                        CHECK (source IN ('manual', 'google_classroom')),
    external_id         TEXT NOT NULL DEFAULT '',
    creator_id          UUID REFERENCES users(id) ON DELETE SET NULL,
    title               TEXT NOT NULL,
    subject             TEXT NOT NULL DEFAULT '',
    description         TEXT NOT NULL DEFAULT '',
    link_url            TEXT NOT NULL DEFAULT '',
    deadline            TIMESTAMPTZ,
    is_lms_deadline_set BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_tasks_group_id_deadline ON tasks(group_id, deadline);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_group_external ON tasks(group_id, external_id) WHERE external_id <> '';

-- 7. 課題のユーザー別進捗
CREATE TABLE IF NOT EXISTS task_progresses (
    task_id      UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_completed BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (task_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_task_progresses_user_id ON task_progresses(user_id);

-- 8. 通知履歴 & 重複送信防止ログ
CREATE TABLE IF NOT EXISTS notification_logs (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    group_id   UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    user_id    UUID REFERENCES users(id) ON DELETE SET NULL,
    type       TEXT NOT NULL CHECK (type IN ('remind', 'summary', 'test')),
    dedupe_key TEXT UNIQUE,
    message    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_notification_logs_group_created ON notification_logs(group_id, created_at DESC);

-- 9. アプリ内掲示板（投稿）
CREATE TABLE IF NOT EXISTS group_posts (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    group_id   UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    author_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    subject    TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    is_pinned  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_group_posts_group_pinned_created ON group_posts(group_id, is_pinned DESC, created_at DESC);

-- 10. アプリ内掲示板（コメント）
CREATE TABLE IF NOT EXISTS group_post_comments (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    post_id    UUID NOT NULL REFERENCES group_posts(id) ON DELETE CASCADE,
    author_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    body       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_group_post_comments_post_created ON group_post_comments(post_id, created_at ASC);
