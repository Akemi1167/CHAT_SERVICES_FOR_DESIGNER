-- Bo cot conversation_id cua attachments (suy lai duoc tu messages, khong mat du lieu).
-- Code moi (API liet ke tep cua nhom) se loi neu chay voi schema nay.
DROP INDEX IF EXISTS ix_attachments_conv_created;
ALTER TABLE attachments DROP COLUMN IF EXISTS conversation_id;
