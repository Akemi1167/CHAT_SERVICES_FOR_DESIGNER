package clientapi

import (
	"github.com/gofiber/fiber/v2"

	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/service/upload"
)

// ---------------- Upload tep dinh kem ----------------
//
// Luong FE (chi tiet: docs/frontend.md#upload-tệp):
//  1. POST /groups/:id/uploads/presign {fileName, contentType, size}
//  2. PUT file len uploadUrl voi DUNG headers tra ve (Content-Type nam trong chu ky)
//  3. POST /groups/:id/messages {attachments: [attachment]} — attachment tra san o buoc 1

type presignReq struct {
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

func (h *Handler) uploadConfigView() fiber.Map {
	if !h.uploads.Enabled() {
		return fiber.Map{"enabled": false}
	}
	return fiber.Map{"enabled": true, "maxSize": h.uploads.MaxBytes()}
}

// PresignUpload: POST /groups/:id/uploads/presign.
func (h *Handler) PresignUpload(c *fiber.Ctx) error {
	me, err := h.currentUser(c)
	if err != nil {
		return fail(c, err)
	}
	if !h.uploads.Enabled() {
		return fail(c, upload.ErrUploadDisabled)
	}
	conv, err := h.resolveGroup(c)
	if err != nil {
		return fail(c, err)
	}
	var req presignReq
	if err := c.BodyParser(&req); err != nil {
		return fail(c, apperr.Invalid("invalid_body", "Body khong hop le"))
	}
	p, err := h.uploads.Presign(c.UserContext(), upload.PresignInput{
		UserID: me.ID, ConversationID: conv.ID,
		FileName: req.FileName, ContentType: req.ContentType, Size: req.Size,
	})
	if err != nil {
		return fail(c, err)
	}
	return ok(c, fiber.Map{
		"uploadUrl": p.UploadURL,
		"method":    p.Method,
		"headers":   p.Headers,
		"expiresAt": p.ExpiresAt,
		"maxSize":   h.uploads.MaxBytes(),
		// Gui nguyen object nay trong attachments[] khi gui tin.
		"attachment": fiber.Map{
			"kind": p.Kind, "url": p.URL, "name": p.Name,
			"mimeType": p.MimeType, "sizeBytes": p.SizeBytes,
		},
	})
}
