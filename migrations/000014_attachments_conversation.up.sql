-- Tab "Tep / Anh" cua nhom: liet ke tep dinh kem theo nhom, moi nhat truoc.
-- Them conversation_id vao attachments (sao tu messages) de loc + phan trang
-- bang 1 index, khong phai quet het tin nhan cua nhom roi moi join tep.
ALTER TABLE attachments ADD COLUMN IF NOT EXISTS conversation_id UUID;

UPDATE attachments a
   SET conversation_id = m.conversation_id
  FROM messages m
 WHERE m.id = a.message_id AND a.conversation_id IS NULL;

-- CO Y de nullable: ban code cu (chua set cot nay) van gui tep duoc trong luc
-- deploy; tep do khong hien o tab, chay lai cau UPDATE tren de bu.

CREATE INDEX IF NOT EXISTS ix_attachments_conv_created
    ON attachments (conversation_id, created_at DESC, id DESC);
