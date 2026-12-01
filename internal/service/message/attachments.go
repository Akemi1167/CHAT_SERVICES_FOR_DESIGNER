package message

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
)

// AttachmentPolicy: luat cho attachments[] khi GUI TIN (moi transport di qua Send).
type AttachmentPolicy struct {
	// AllowedHosts: host URL duoc chap nhan (khop chinh xac hoac subdomain).
	// Rong = moi host (chi bat http/https).
	AllowedHosts []string
	// MaxPerMessage: so tep toi da / tin (<= 0 = 10).
	MaxPerMessage int
}

// SetAttachmentPolicy goi luc wiring (app.New).
func (s *Service) SetAttachmentPolicy(p AttachmentPolicy) { s.attachPolicy = p }

var validKinds = map[string]bool{"image": true, "gif": true, "video": true, "audio": true, "file": true}

// Normalize kiem va chuan hoa attachments; loi -> 400, KHONG tao tin.
//
// Chan: URL khong phai http/https (javascript:, data:... -> XSS khi FE ve link),
// host ngoai danh sach (anh tu domain la / theo doi nguoi xem), qua nhieu tep.
func (p AttachmentPolicy) Normalize(in []domain.Attachment) ([]domain.Attachment, error) {
	max := p.MaxPerMessage
	if max <= 0 {
		max = 10
	}
	if len(in) > max {
		return nil, apperr.Invalid("too_many_attachments", "Qua nhieu tep trong mot tin").
			WithDetail("max", max)
	}
	out := make([]domain.Attachment, 0, len(in))
	for _, a := range in {
		raw := strings.TrimSpace(a.URL)
		if len(raw) > 2048 {
			return nil, apperr.Invalid("invalid_attachment_url", "URL tep qua dai")
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
			return nil, apperr.Invalid("invalid_attachment_url", "URL tep khong hop le (chi nhan http/https)")
		}
		if !hostAllowed(u.Hostname(), p.AllowedHosts) {
			return nil, apperr.Invalid("attachment_host_not_allowed",
				"Tep phai upload qua Chat (POST .../uploads/presign)").WithDetail("host", u.Hostname())
		}
		a.URL = raw

		a.Kind = strings.ToLower(strings.TrimSpace(a.Kind))
		if !validKinds[a.Kind] {
			a.Kind = kindFromMime(a.MimeType)
		}
		a.Name = truncateRunes(strings.TrimSpace(a.Name), 512)
		a.MimeType = truncateRunes(strings.ToLower(strings.TrimSpace(a.MimeType)), 128)
		if a.SizeBytes < 0 || a.Width < 0 || a.Height < 0 || a.DurationMs < 0 {
			return nil, apperr.Invalid("invalid_attachment", "Thong tin tep khong hop le (so am)")
		}
		out = append(out, a)
	}
	return out, nil
}

func hostAllowed(host string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range allowed {
		h = strings.ToLower(strings.TrimSpace(h))
		if h != "" && (host == h || strings.HasSuffix(host, "."+h)) {
			return true
		}
	}
	return false
}

func kindFromMime(mime string) string {
	mime = strings.ToLower(mime)
	switch {
	case mime == "image/gif":
		return "gif"
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case strings.HasPrefix(mime, "video/"):
		return "video"
	case strings.HasPrefix(mime, "audio/"):
		return "audio"
	default:
		return "file"
	}
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
