package handler

import (
	"github.com/gofiber/fiber/v2"

	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/pkg/httpresp"
	"github.com/abc-workspace/chat-service/internal/repository"
	"github.com/abc-workspace/chat-service/internal/service/upload"
	"github.com/abc-workspace/chat-service/internal/transport/httpserver/middleware"
)

// UploadHandler: POST /api/v1/conversations/:id/uploads/presign (snake_case).
// Cung service voi /api/client/v1/chat/groups/:id/uploads/presign.
type UploadHandler struct {
	uploads *upload.Service
	store   repository.Store
}

func NewUploadHandler(uploads *upload.Service, store repository.Store) *UploadHandler {
	return &UploadHandler{uploads: uploads, store: store}
}

type presignReq struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

func (h *UploadHandler) Presign(c *fiber.Ctx) error {
	id, err := middleware.Identity(c)
	if err != nil {
		return httpresp.Fail(c, err)
	}
	if !h.uploads.Enabled() {
		return httpresp.Fail(c, upload.ErrUploadDisabled)
	}
	convID, err := convIDParam(c, h.store)
	if err != nil {
		return httpresp.Fail(c, err)
	}
	var req presignReq
	if err := c.BodyParser(&req); err != nil {
		return httpresp.Fail(c, apperr.Invalid("invalid_body", "Body khong hop le"))
	}
	p, err := h.uploads.Presign(c.UserContext(), upload.PresignInput{
		UserID: id.UserID, ConversationID: convID,
		FileName: req.FileName, ContentType: req.ContentType, Size: req.Size,
	})
	if err != nil {
		return httpresp.Fail(c, err)
	}
	return httpresp.OK(c, fiber.Map{
		"upload_url": p.UploadURL,
		"method":     p.Method,
		"headers":    p.Headers,
		"expires_at": p.ExpiresAt,
		"max_size":   h.uploads.MaxBytes(),
		"attachment": fiber.Map{
			"kind": p.Kind, "url": p.URL, "name": p.Name,
			"mime_type": p.MimeType, "size_bytes": p.SizeBytes,
		},
	})
}
