-- Web Push: moi trinh duyet / thiet bi nguoi dung cho phep nhan thong bao = 1 dong.
-- endpoint la URL cua push service (FCM, Mozilla, Apple, WNS) — duy nhat toan he thong:
-- cung trinh duyet dang nhap user khac thi dong do chuyen sang user moi.
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint        TEXT NOT NULL,
    p256dh          VARCHAR(128) NOT NULL,     -- khoa cong khai ECDH cua trinh duyet (base64url)
    auth            VARCHAR(64)  NOT NULL,     -- auth secret 16 byte (base64url)
    user_agent      VARCHAR(512) NOT NULL DEFAULT '',
    expires_at      TIMESTAMPTZ,               -- PushSubscription.expirationTime (thuong NULL)
    failure_count   INT NOT NULL DEFAULT 0,    -- so lan gui loi lien tiep (thanh cong -> ve 0)
    last_error      VARCHAR(512) NOT NULL DEFAULT '',
    last_success_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_push_subscriptions_endpoint ON push_subscriptions (endpoint);
CREATE INDEX IF NOT EXISTS ix_push_subscriptions_user ON push_subscriptions (user_id, updated_at DESC);
