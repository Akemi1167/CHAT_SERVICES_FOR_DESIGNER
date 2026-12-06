// Package clientview dung hinh dang JSON cua be mat /api/client/v1/chat/* theo
// hop dong voi CMS: camelCase, chi phoi ra truong UI can.
//
// Ca REST (clientapi) va realtime (WebSocket tren be mat nay) deu goi package
// nay, de hai duong khong bao gio lech ten truong.
package clientview

import (
	"strings"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/service/card"
)

// User: ho so nguoi dung cho UI.
//
// CO Y khong tra: external_id, status, synced_at, is_designer, last_seen_at,
// created_at/updated_at — do la truong noi bo cua Chat, khong thuoc hop dong.
func User(u *domain.User) map[string]any {
	if u == nil {
		return nil
	}
	view := map[string]any{
		"id":        u.ID.String(),
		"actorId":   u.ActorID,
		"name":      u.DisplayName,
		"avatarUrl": u.AvatarURL,
		"role":      u.DisplayRole(),
		// LivePresence, KHONG phai u.Presence: online ma last_seen_at qua cu
		// (instance giu ket noi da chet) phai hien offline.
		"presence": string(u.LivePresence()),
		"openId":   u.OpenID,
		"email":    u.Email,
		"username": u.Username,
	}
	// Ly do OFF do CMS dat (vd "Nghi phep 01/12"): FE hien "OFF · <ly do>".
	if u.Presence == domain.PresenceOffDuty && u.PresenceReason != "" {
		view["presenceReason"] = u.PresenceReason
	}
	if u.CMSUserID != nil {
		view["cmsUserId"] = *u.CMSUserID
	}
	if u.CMSProfile != nil {
		view["profile"] = map[string]any(u.CMSProfile)
	}
	return view
}

// Message: 1 tin nhan. actorID = nguoi DANG XEM, dung de loc nut cua card
// theo visibleTo va liet ke action nguoi do duoc bam.
func Message(m *domain.Message, actorID string) map[string]any {
	if m == nil {
		return nil
	}
	view := map[string]any{
		"id":             m.ID.String(),
		"conversationId": m.ConversationID.String(),
		"type":           string(m.Type),
		"senderType":     string(m.SenderType),
		"text":           m.Content,
		"createdAt":      m.CreatedAt,
		"clientMsgId":    m.ClientMsgID,
	}
	if m.SenderID != nil {
		view["senderId"] = m.SenderID.String()
	}
	if m.Sender != nil {
		view["sender"] = User(m.Sender)
	}
	if m.ThreadID != nil {
		view["threadRootId"] = m.ThreadID.String()
	}
	if len(m.Attachments) > 0 {
		view["attachments"] = Attachments(m.Attachments)
	}
	if m.BotSender != nil {
		view["bot"] = map[string]any(m.BotSender)
	}
	if m.Metadata != nil {
		view["metadata"] = map[string]any(m.Metadata)
	}
	if m.ReplyToID != nil {
		view["replyToId"] = m.ReplyToID.String()
	}
	// Nhac ten @: FE ve chip @<Ho ten> theo actor, to noi bat tin nhac toi minh.
	if len(m.Mentions) > 0 || m.MentionAll {
		mentions := []string(m.Mentions)
		if mentions == nil {
			mentions = []string{}
		}
		view["mentions"] = mentions
		view["mentionAll"] = m.MentionAll
		view["mentionedMe"] = actorID != "" && m.Mentions.Has(actorID)
		view["mentionUsers"] = MentionUsers(m)
	}
	if m.ReplyCount > 0 {
		view["replyCount"] = m.ReplyCount
	}
	if m.ThreadCount > 0 {
		view["threadCount"] = m.ThreadCount
	}
	if m.Card != nil {
		view["card"] = map[string]any(card.FilterForViewer(m.Card, actorID))
		view["cardVersion"] = m.CardVersion
		view["actions"] = card.Actions(m.Card, actorID)
	}
	return view
}

// MentionUsers: ho so ngan cua nguoi duoc nhac, cung thu tu `mentions`, de FE ve chip
// @Ho ten ma khong phai tu tra actorId. Repository chua dien (vd tin vua tao trong bo nho)
// thi van tra du actorId, ten de trong.
func MentionUsers(m *domain.Message) []map[string]any {
	byKey := make(map[string]*domain.User, len(m.MentionUsers))
	for i := range m.MentionUsers {
		u := &m.MentionUsers[i]
		byKey[u.MentionKey()] = u
		if u.ActorID != "" {
			byKey[u.ActorID] = u
		}
	}
	out := make([]map[string]any, 0, len(m.Mentions))
	for _, k := range m.Mentions {
		item := map[string]any{"actorId": k, "name": "", "username": "", "role": "", "avatarUrl": ""}
		if u, ok := byKey[k]; ok && u.ID != uuid.Nil {
			item["name"] = u.DisplayName
			item["username"] = u.Username
			item["role"] = u.DisplayRole()
			item["avatarUrl"] = u.AvatarURL
		}
		out = append(out, item)
	}
	return out
}

// ThreadTitle: ten hien tren sidebar cho 1 thread.
// Card don => "WEB-... · <tieu de>"; tin thuong => dong dau cua noi dung (toi da 80 ky tu).
func ThreadTitle(m *domain.Message) string {
	if m == nil {
		return ""
	}
	if h, ok := m.Card["header"].(map[string]any); ok {
		code, _ := h["code"].(string)
		title, _ := h["title"].(string)
		switch {
		case code != "" && title != "":
			return code + " · " + title
		case title != "":
			return title
		case code != "":
			return code
		}
	}
	// Card kieu cu: title o cap ngoai cung, khong co header.
	if t, ok := m.Card["title"].(string); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t)
	}
	text, _, _ := strings.Cut(strings.TrimSpace(m.Content), "\n")
	if r := []rune(text); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return text
}

// Preview: dong xem truoc tren thanh ben kieu Lark — "Nguoi gui: noi dung".
// Tin he thong khong co ten nguoi gui; tin chi co tep => "[image]", "[file]"...
func Preview(m *domain.Message) string {
	if m == nil {
		return ""
	}
	text := ThreadTitle(m)
	if text == "" && len(m.Attachments) > 0 {
		text = "[" + m.Attachments[0].Kind + "]"
	}
	name := ""
	switch {
	case m.Sender != nil:
		name = m.Sender.DisplayName
	case m.BotSender != nil:
		name, _ = m.BotSender["name"].(string)
	}
	if name == "" || text == "" {
		return text
	}
	return name + ": " + text
}

// Messages: danh sach tin nhan, cung goc nhin.
func Messages(items []domain.Message, actorID string) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for i := range items {
		out = append(out, Message(&items[i], actorID))
	}
	return out
}

// Notification: 1 thong bao.
func Notification(n *domain.Notification) map[string]any {
	if n == nil {
		return nil
	}
	view := map[string]any{
		"id":        n.ID.String(),
		"text":      n.Text,
		"read":      n.Read,
		"createdAt": n.CreatedAt,
	}
	if n.MessageID != nil {
		view["messageId"] = n.MessageID.String()
	}
	// Vi tri cua tin: FE mo nhom conversationId; co threadRootId thi mo thread
	// do roi cuon toi messageId (card cua mot phan nam trong thread card goc).
	if n.ConversationID != nil {
		view["conversationId"] = n.ConversationID.String()
	}
	if n.GroupID != "" {
		view["groupId"] = n.GroupID
	}
	if n.ThreadRootID != nil {
		view["threadRootId"] = n.ThreadRootID.String()
	}
	if n.Payload != nil {
		view["payload"] = map[string]any(n.Payload)
	}
	if n.ReadAt != nil {
		view["readAt"] = *n.ReadAt
	}
	return view
}

// Notifications: danh sach thong bao, cung goc nhin.
func Notifications(items []domain.Notification) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for i := range items {
		out = append(out, Notification(&items[i]))
	}
	return out
}

// Page: pageInfo cua be mat nay.
func Page(nextCursor string, hasMore bool) map[string]any {
	return map[string]any{"nextCursor": nextCursor, "hasMore": hasMore}
}

// Payload doi payload cua 1 event realtime sang hinh dang cua be mat nay.
// Dung lam ClientRenderer cho realtime.Hub (xem router.go).
//
// actorID = nguoi nhan frame, de card duoc loc dung goc nhin.
func Payload(payload any, actorID string) any {
	switch p := payload.(type) {
	case nil:
		return nil
	case *domain.Message:
		return Message(p, actorID)
	case domain.Message:
		return Message(&p, actorID)
	case *domain.Notification:
		return Notification(p)
	case domain.Notification:
		return Notification(&p)
	case map[string]any:
		// Payload dang map (read, typing, presence, reload) chi co khoa don gian
		// nen doi snake_case -> camelCase la du va dung.
		return CamelKeys(p)
	default:
		return p
	}
}

// CamelKeys doi khoa snake_case sang camelCase, de quy vao map/slice con.
func CamelKeys(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[camel(k)] = camelValue(v)
	}
	return out
}

func camelValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return CamelKeys(t)
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = camelValue(t[i])
		}
		return out
	default:
		return v
	}
}

// camel: "conversation_id" -> "conversationId". Khoa khong co "_" giu nguyen.
func camel(s string) string {
	if !strings.Contains(s, "_") {
		return s
	}
	parts := strings.Split(s, "_")
	var b strings.Builder
	b.Grow(len(s))
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 || b.Len() == 0 {
			b.WriteString(p)
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		b.WriteString(p[1:])
	}
	return b.String()
}

// Attachments: tep dinh kem dang camelCase (truoc day tra nguyen struct domain
// nen ra snake_case, lech voi request va moi truong khac cua be mat nay).
func Attachments(in []domain.Attachment) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for i := range in {
		out = append(out, Attachment(&in[i]))
	}
	return out
}

// Attachment: 1 tep dinh kem (camelCase).
func Attachment(a *domain.Attachment) map[string]any {
	item := map[string]any{
		"id":        a.ID.String(),
		"messageId": a.MessageID.String(),
		"kind":      a.Kind,
		"url":       a.URL,
		"name":      a.Name,
		"mimeType":  a.MimeType,
		"sizeBytes": a.SizeBytes,
		"createdAt": a.CreatedAt,
	}
	if a.Width > 0 || a.Height > 0 {
		item["width"] = a.Width
		item["height"] = a.Height
	}
	if a.DurationMs > 0 {
		item["durationMs"] = a.DurationMs
	}
	return item
}

// GroupFile: 1 dong cua tab "Tep / Anh" = tep + nguoi gui / luc gui cua tin chua no
// (FE bam vao nhay toi tin qua messageId).
func GroupFile(a *domain.Attachment, m *domain.Message) map[string]any {
	item := Attachment(a)
	item["sentAt"] = a.CreatedAt
	if m == nil {
		return item
	}
	item["sentAt"] = m.CreatedAt
	item["senderType"] = string(m.SenderType)
	if m.SenderID != nil {
		item["senderId"] = m.SenderID.String()
	}
	if m.Sender != nil {
		item["sender"] = User(m.Sender)
	}
	if m.BotSender != nil {
		item["bot"] = map[string]any(m.BotSender)
	}
	return item
}
