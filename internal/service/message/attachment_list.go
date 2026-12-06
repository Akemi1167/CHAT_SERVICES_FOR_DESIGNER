package message

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/pkg/paging"
	"github.com/abc-workspace/chat-service/internal/repository"
)

// Nhom loai tep cho tab cua FE: "media" = anh/video, "file" = tai lieu (ca audio).
var kindAliases = map[string][]string{
	"media": {"image", "gif", "video"},
	"file":  {"file", "audio"},
}

// ParseAttachmentKinds doc ?kind= : rong = moi loai; "media" / "file" la nhom;
// hoac liet ke loai cu the cach nhau dau phay (image,gif,video,audio,file).
func ParseAttachmentKinds(raw string) ([]string, error) {
	var out []string
	add := func(k string) {
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	for part := range strings.SplitSeq(raw, ",") {
		k := strings.ToLower(strings.TrimSpace(part))
		switch {
		case k == "" || k == "all":
			continue
		case kindAliases[k] != nil:
			for _, x := range kindAliases[k] {
				add(x)
			}
		case validKinds[k]:
			add(k)
		default:
			return nil, apperr.Invalid("invalid_attachment_kind",
				"kind chi nhan media, file, image, gif, video, audio").WithDetail("kind", k)
		}
	}
	return out, nil
}

type ListAttachmentsInput struct {
	ActorID        uuid.UUID
	ConversationID uuid.UUID
	Kinds          []string
}

// AttachmentItem: 1 tep kem tin nhan chua no (nguoi gui, luc gui) de FE nhay toi tin.
type AttachmentItem struct {
	Attachment domain.Attachment
	// Message nil neu tin vua bi xoa giua 2 query (hiem).
	Message *domain.Message
}

// ListAttachments: tab "Tep / Anh" cua nhom — chi tep o tin GOC (khong tinh thread),
// moi nhat truoc, phan trang cursor. Chi thanh vien nhom duoc xem.
func (s *Service) ListAttachments(ctx context.Context, in ListAttachmentsInput, p paging.Page) ([]AttachmentItem, paging.PageInfo, error) {
	if _, err := s.convs.EnsureMember(ctx, in.ConversationID, in.ActorID); err != nil {
		return nil, paging.PageInfo{}, err
	}
	rows, err := s.store.Messages().ListAttachments(ctx, repository.AttachmentFilter{
		ConversationID: in.ConversationID,
		Kinds:          in.Kinds,
		OnlyRoot:       true,
	}, p)
	if err != nil {
		return nil, paging.PageInfo{}, err
	}
	atts, info := paging.Build(rows, p, func(a domain.Attachment) (time.Time, string) {
		return a.CreatedAt, a.ID.String()
	})

	ids := make([]uuid.UUID, 0, len(atts))
	seen := make(map[uuid.UUID]bool, len(atts))
	for _, a := range atts {
		if !seen[a.MessageID] {
			seen[a.MessageID] = true
			ids = append(ids, a.MessageID)
		}
	}
	msgs, err := s.store.Messages().ListByIDs(ctx, ids)
	if err != nil {
		return nil, paging.PageInfo{}, err
	}
	byID := make(map[uuid.UUID]*domain.Message, len(msgs))
	for i := range msgs {
		byID[msgs[i].ID] = &msgs[i]
	}

	out := make([]AttachmentItem, 0, len(atts))
	for _, a := range atts {
		out = append(out, AttachmentItem{Attachment: a, Message: byID[a.MessageID]})
	}
	return out, info, nil
}
