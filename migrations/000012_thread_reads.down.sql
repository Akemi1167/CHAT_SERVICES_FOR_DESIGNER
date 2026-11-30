-- Xoa moc da doc cua tung thread (khong khoi phuc duoc). Unread nhom van dung
-- conversation_members.last_read_at nhung code cu se dem ca tin trong thread.
DROP INDEX IF EXISTS ix_msg_thread_created;
DROP TABLE IF EXISTS thread_reads;
