// Package upload cap URL ky san de FE upload tep dinh kem thang len S3.
//
// Luong: FE xin presign (kem nhom, ten, loai, dung luong) -> PUT file len
// uploadUrl -> gui tin nhan voi attachments[].url = url tra ve.
// Chat khong nhan bytes file, chi kiem quyen + ky + tra URL cong khai.
package upload

import (
	"context"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/objectstore"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/repository"
)

// Signer: phan S3 (objectstore.Client). Interface de test khong can S3 that.
type Signer interface {
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (*objectstore.PresignedPut, error)
	PublicURL(key string) string
}

type Options struct {
	KeyPrefix    string
	TTL          time.Duration
	MaxBytes     int64
	AllowedTypes []string // ho tro "image/*", "application/vnd.openxmlformats-officedocument.*"
	DeniedTypes  []string
}

type Service struct {
	store  repository.Store
	signer Signer // nil = tat upload
	opts   Options
	now    func() time.Time
}

func New(store repository.Store, signer Signer, opts Options) *Service {
	if opts.TTL <= 0 {
		opts.TTL = 10 * time.Minute
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 50 << 20
	}
	return &Service{store: store, signer: signer, opts: opts, now: time.Now}
}

func (s *Service) Enabled() bool { return s != nil && s.signer != nil }

// MaxBytes: dung luong toi da 1 tep (FE chan som truoc khi xin presign).
func (s *Service) MaxBytes() int64 { return s.opts.MaxBytes }

type PresignInput struct {
	UserID         uuid.UUID
	ConversationID uuid.UUID
	FileName       string
	ContentType    string
	Size           int64
}

type Presigned struct {
	UploadURL string
	Method    string
	Headers   map[string]string
	// URL / Kind / Name / MimeType / SizeBytes: dien thang vao attachments[] khi gui tin.
	URL       string
	Key       string
	Kind      string
	Name      string
	MimeType  string
	SizeBytes int64
	ExpiresAt time.Time
}

var (
	ErrUploadDisabled = apperr.Invalid("upload_disabled", "Chua bat upload tep (S3_ENABLED=false)")
	errSizeRequired   = apperr.Invalid("size_required", "Thieu dung luong tep (size > 0)")
	errTypeRequired   = apperr.Invalid("content_type_required", "Thieu loai tep (contentType)")
)

// Presign kiem: thanh vien nhom, nhom khong phai chat rieng voi bot, loai tep,
// dung luong; roi ky URL PUT cho mot key moi.
func (s *Service) Presign(ctx context.Context, in PresignInput) (*Presigned, error) {
	if !s.Enabled() {
		return nil, ErrUploadDisabled
	}
	contentType := normalizeType(in.ContentType)
	if contentType == "" {
		return nil, errTypeRequired
	}
	if in.Size <= 0 {
		return nil, errSizeRequired
	}
	if in.Size > s.opts.MaxBytes {
		return nil, apperr.Invalid("file_too_large", "Tep vuot qua dung luong cho phep").
			WithDetail("maxSize", s.opts.MaxBytes)
	}
	if !TypeAllowed(contentType, s.opts.AllowedTypes, s.opts.DeniedTypes) {
		return nil, apperr.Invalid("file_type_not_allowed", "Loai tep nay khong duoc gui").
			WithDetail("contentType", contentType)
	}

	// Khong phai thanh vien -> apperr.ErrNotMember (403), giong gui tin.
	if _, err := s.store.Conversations().GetMember(ctx, in.ConversationID, in.UserID); err != nil {
		return nil, err
	}
	conv, err := s.store.Conversations().GetMeta(ctx, in.ConversationID)
	if err != nil {
		return nil, err
	}
	if conv.IsBotDM() {
		return nil, apperr.ErrBotDMReadOnly
	}

	name := SafeFileName(in.FileName)
	key := s.objectKey(in.ConversationID, name)
	put, err := s.signer.PresignPut(ctx, key, contentType, in.Size, s.opts.TTL)
	if err != nil {
		return nil, apperr.Internal("presign_failed", "Khong tao duoc link upload, thu lai sau").Wrap(err)
	}
	return &Presigned{
		UploadURL: put.URL, Method: put.Method, Headers: put.Headers,
		URL: s.signer.PublicURL(key), Key: key,
		Kind: KindOf(contentType), Name: name, MimeType: contentType, SizeBytes: in.Size,
		ExpiresAt: put.ExpiresAt,
	}, nil
}

// objectKey: <prefix><conversationId>/<yyyy>/<mm>/<uuid>/<ten tep>.
// UUID rieng moi lan -> khong ghi de file cu, URL khong doan duoc.
func (s *Service) objectKey(convID uuid.UUID, name string) string {
	prefix := strings.Trim(s.opts.KeyPrefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	now := s.now().UTC()
	return prefix + convID.String() + "/" + now.Format("2006/01") + "/" + uuid.NewString() + "/" + name
}

// normalizeType: bo tham so (";charset=..."), chu thuong.
func normalizeType(ct string) string {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.ToLower(strings.TrimSpace(ct))
}

// TypeAllowed: denied thang tuyet doi; allowed rong = cho moi loai (tru denied).
func TypeAllowed(contentType string, allowed, denied []string) bool {
	ct := normalizeType(contentType)
	for _, d := range denied {
		if matchType(ct, d) {
			return false
		}
	}
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if matchType(ct, a) {
			return true
		}
	}
	return false
}

func matchType(ct, pattern string) bool {
	pattern = normalizeType(pattern)
	if pattern == "" {
		return false
	}
	if p, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(ct, p)
	}
	return ct == pattern
}

// KindOf: loai attachment theo MIME (image | gif | video | audio | file).
func KindOf(contentType string) string {
	ct := normalizeType(contentType)
	switch {
	case ct == "image/gif":
		return "gif"
	case strings.HasPrefix(ct, "image/") && ct != "image/vnd.adobe.photoshop":
		return "image"
	case strings.HasPrefix(ct, "video/"):
		return "video"
	case strings.HasPrefix(ct, "audio/"):
		return "audio"
	default:
		return "file"
	}
}

// SafeFileName: chi giu ten (bo duong dan), ky tu an toan cho key S3 / URL,
// toi da 100 ky tu, giu duoi file. Tieng Viet bo dau thanh chu thuong ASCII.
func SafeFileName(name string) string {
	name = path.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if name == "." || name == "/" {
		name = ""
	}
	var b strings.Builder
	for _, r := range foldVietnamese(name) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)), r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	if out == "" {
		return "file"
	}
	if len(out) > 100 {
		ext := path.Ext(out)
		if len(ext) > 12 {
			ext = ""
		}
		out = out[:100-len(ext)] + ext
	}
	return out
}

var vnFold = strings.NewReplacer(
	"à", "a", "á", "a", "ả", "a", "ã", "a", "ạ", "a", "ă", "a", "ằ", "a", "ắ", "a", "ẳ", "a", "ẵ", "a", "ặ", "a",
	"â", "a", "ầ", "a", "ấ", "a", "ẩ", "a", "ẫ", "a", "ậ", "a", "đ", "d",
	"è", "e", "é", "e", "ẻ", "e", "ẽ", "e", "ẹ", "e", "ê", "e", "ề", "e", "ế", "e", "ể", "e", "ễ", "e", "ệ", "e",
	"ì", "i", "í", "i", "ỉ", "i", "ĩ", "i", "ị", "i",
	"ò", "o", "ó", "o", "ỏ", "o", "õ", "o", "ọ", "o", "ô", "o", "ồ", "o", "ố", "o", "ổ", "o", "ỗ", "o", "ộ", "o",
	"ơ", "o", "ờ", "o", "ớ", "o", "ở", "o", "ỡ", "o", "ợ", "o",
	"ù", "u", "ú", "u", "ủ", "u", "ũ", "u", "ụ", "u", "ư", "u", "ừ", "u", "ứ", "u", "ử", "u", "ữ", "u", "ự", "u",
	"ỳ", "y", "ý", "y", "ỷ", "y", "ỹ", "y", "ỵ", "y",
)

func foldVietnamese(s string) string { return vnFold.Replace(strings.ToLower(s)) }

// compile-time: objectstore.Client dung lam Signer.
var _ Signer = (*objectstore.Client)(nil)
