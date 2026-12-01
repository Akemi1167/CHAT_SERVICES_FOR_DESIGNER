// Package presence quan ly trang thai online/OFF cua nguoi dung.
//
// Hai nguon cap nhat:
//   - Chat tu biet: mo/dong WebSocket (online <-> offline)
//   - CMS bao sang: PUT /bot/v1/presence (vd lich OFF, het ca) kem ly do
//
// Su kien chi phat cho nhung nguoi CHUNG hoi thoai, khong broadcast toan he thong.
package presence

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/realtime"
	"github.com/abc-workspace/chat-service/internal/repository"
)

type Service struct {
	store repository.Store
	hub   *realtime.Hub
	log   *slog.Logger

	// heartbeat: chu ky lam tuoi last_seen_at cho nguoi dang noi vao instance nay.
	heartbeat time.Duration
}

func New(store repository.Store, hub *realtime.Hub) *Service {
	return &Service{store: store, hub: hub, heartbeat: domain.DefaultPresenceHeartbeat, log: slog.Default().With("component", "service.presence")}
}

// SetOnline goi khi WebSocket mo/dong.
//
// OFF do CMS dat (off_duty: lich nghi, het ca...) GIU NGUYEN ca khi nguoi do mo
// hay dong web chat — chi CMS go duoc (PUT /bot/v1/presence status "on").
// Truoc day mo WS ghi de thanh online va xoa ly do, dong tab thi thanh offline:
// mo web chat 1 lan la mat trang thai nghi.
func (s *Service) SetOnline(ctx context.Context, userID uuid.UUID, online bool) error {
	u, err := s.store.Users().GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.Presence == domain.PresenceOffDuty {
		return nil
	}
	status := domain.PresenceOffline
	if online {
		status = domain.PresenceOnline
	}
	return s.set(ctx, userID, status, "")
}

// Item la mot dong trong PUT /bot/v1/presence.
type Item struct {
	ActorID string
	Status  string // on | off | off_duty
	Reason  string
}

// SetMany cap nhat nhieu nguoi cung luc (CMS goi sang). Tra so dong da cap nhat.
func (s *Service) SetMany(ctx context.Context, items []Item) (int, error) {
	updated := 0
	for _, it := range items {
		actorID := strings.TrimSpace(it.ActorID)
		if actorID == "" {
			continue
		}
		u, err := s.store.Users().GetByActorID(ctx, actorID)
		if err != nil {
			s.log.Warn("presence: khong tim thay actor", "actor_id", actorID)
			continue
		}
		if statusFrom(it.Status) == domain.PresenceOffDuty {
			err = s.set(ctx, u.ID, domain.PresenceOffDuty, strings.TrimSpace(it.Reason))
		} else {
			// CMS go OFF: tro ve trang thai ket noi that (CMS khong biet ai dang mo tab).
			err = s.clearOffDuty(ctx, u.ID)
		}
		if err != nil {
			s.log.Error("presence: cap nhat that bai", "actor_id", actorID, "err", err)
			continue
		}
		updated++
	}
	return updated, nil
}

// statusFrom: CMS chi bao trang thai LAM VIEC — "off" (co hay khong ly do) la
// off_duty (hien chu OFF canh ten), con lai la het OFF. CMS khong biet ai dang
// mo tab nen khong co nghia "offline".
func statusFrom(status string) domain.Presence {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "off", "off_duty", "offduty", "leave":
		return domain.PresenceOffDuty
	default:
		return domain.PresenceOnline
	}
}

// clearOffDuty: CMS go OFF -> online / offline theo ket noi.
//
// Dang noi vao instance NAY thi chac chan online. Khong thi co the dang noi vao
// instance KHAC (nhieu pod + Redis): ghi presence=online nhung last_seen_at da
// qua PRESENCE_TTL -> LivePresence doc ra offline ngay, con heartbeat cua pod
// giu ket noi (chi cham dong dang online) se lam tuoi lai trong <= 1 chu ky.
// Ghi thang offline thi nguoi do ket offline toi khi mo lai tab.
func (s *Service) clearOffDuty(ctx context.Context, userID uuid.UUID) error {
	now := time.Now().UTC()
	if s.hub != nil && s.hub.IsOnline(userID) {
		return s.setAt(ctx, userID, domain.PresenceOnline, "", now, domain.PresenceOnline)
	}
	ttl := domain.PresenceTTL()
	if ttl <= 0 {
		// Tat het han: khong co cach "online nhung da cu", ghi offline.
		return s.setAt(ctx, userID, domain.PresenceOffline, "", now, domain.PresenceOffline)
	}
	return s.setAt(ctx, userID, domain.PresenceOnline, "", now.Add(-ttl-time.Second), domain.PresenceOffline)
}

func (s *Service) set(ctx context.Context, userID uuid.UUID, status domain.Presence, reason string) error {
	return s.setAt(ctx, userID, status, reason, time.Now().UTC(), status)
}

// setAt ghi presence + last_seen_at, phat `shown` (trang thai nguoi khac nen thay).
func (s *Service) setAt(ctx context.Context, userID uuid.UUID, status domain.Presence, reason string, seenAt time.Time, shown domain.Presence) error {
	if err := s.store.Users().UpdatePresenceWithReason(ctx, userID, status, reason, seenAt); err != nil {
		return err
	}
	s.publish(ctx, userID, shown, reason)
	return nil
}

func (s *Service) publish(ctx context.Context, userID uuid.UUID, status domain.Presence, reason string) {
	if s.hub == nil {
		return
	}
	peers, err := s.store.Conversations().ListPeerUserIDs(ctx, userID)
	if err != nil {
		s.log.Error("presence: lay danh sach nguoi lien quan that bai", "err", err)
		return
	}
	if len(peers) == 0 {
		return
	}

	actorID := ""
	if u, err := s.store.Users().GetByID(ctx, userID); err == nil {
		actorID = u.ActorID
	}
	s.hub.Publish(ctx, realtime.NewEvent(realtime.EventPresence, "", peers, map[string]any{
		"user_id":  userID,
		"actor_id": actorID,
		"presence": string(status),
		"reason":   reason,
		"online":   status == domain.PresenceOnline,
	}))
}

// SetHeartbeat doi chu ky lam tuoi (chi goi luc wiring). <=0 => tat heartbeat.
func (s *Service) SetHeartbeat(d time.Duration) { s.heartbeat = d }

// Run lam tuoi last_seen_at cho nhung nguoi dang mo WebSocket tren instance nay.
//
// Khong co job nay thi khi process bi kill, cot presence mac ket o "online"
// vinh vien (hook dong ket noi khong chay). Co job nay thi last_seen_at ngung
// moi va User.LivePresence() tu tra offline sau domain.PresenceTTL().
func (s *Service) Run(ctx context.Context) error {
	if s.hub == nil || s.heartbeat <= 0 {
		s.log.Info("presence heartbeat: tat")
		<-ctx.Done()
		return nil
	}
	s.log.Info("presence heartbeat", "chu_ky", s.heartbeat, "het_han_sau", domain.PresenceTTL())

	t := time.NewTicker(s.heartbeat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			ids := s.hub.OnlineUserIDs()
			if len(ids) == 0 {
				continue
			}
			n, err := s.store.Users().TouchLastSeen(ctx, ids, time.Now().UTC())
			if err != nil {
				s.log.Error("presence heartbeat that bai", "err", err)
				continue
			}
			s.log.Debug("presence heartbeat", "ket_noi", len(ids), "dong_cap_nhat", n)
		}
	}
}
