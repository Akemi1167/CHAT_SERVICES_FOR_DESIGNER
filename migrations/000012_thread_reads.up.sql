-- Moc "da doc" RIENG cho tung thread (tach unread nhom va unread thread).
-- conversation_members.last_read_at tu gio CHI tinh tin goc cua nhom (thread_id IS NULL);
-- tin trong thread tinh theo bang nay. Chua co dong = chua mo thread lan nao -> moi tin la chua doc.
CREATE TABLE IF NOT EXISTS thread_reads (
    thread_id            UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id      UUID NOT NULL,
    last_read_message_id UUID,
    last_read_at         TIMESTAMPTZ NOT NULL,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (thread_id, user_id)
);
CREATE INDEX IF NOT EXISTS ix_thread_reads_user_conv ON thread_reads (user_id, conversation_id);

-- Dem tin chua doc trong thread: loc theo thread_id + created_at.
CREATE INDEX IF NOT EXISTS ix_msg_thread_created
    ON messages (thread_id, created_at) WHERE thread_id IS NOT NULL AND deleted_at IS NULL;

-- Giu nguyen trang thai cu: truoc day moc doc cua nhom tinh ca tin trong thread,
-- nen moi thread da co tin duoc coi la doc toi cung moc do (khong bung unread sau khi deploy).
INSERT INTO thread_reads (thread_id, user_id, conversation_id, last_read_message_id, last_read_at)
SELECT DISTINCT m.thread_id, cm.user_id, cm.conversation_id, NULL::uuid, cm.last_read_at
  FROM messages m
  JOIN conversation_members cm
    ON cm.conversation_id = m.conversation_id AND cm.left_at IS NULL AND cm.last_read_at IS NOT NULL
 WHERE m.thread_id IS NOT NULL AND m.deleted_at IS NULL
ON CONFLICT DO NOTHING;
