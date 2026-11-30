// Package push gui Web Push cho moi thong bao (bang notifications) toi moi trinh
// duyet nguoi nhan da dang ky — kenh thu 2 ben canh frame WS `notification`,
// de nguoi dung thay thong bao ca khi da dong tab.
//
// Gui bat dong bo qua hang doi trong RAM (at-most-once): Create thong bao khong bao
// gio phai doi push service. Instance nao tao thong bao thi instance do gui.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/repository"
	"github.com/abc-workspace/chat-service/internal/webpush"
)

// Sender: client webpush (interface de test thay bang ban gia).
type Sender interface {
	Send(ctx context.Context, t webpush.Target, payload []byte) (webpush.Result, error)
	PublicKey() string
}

// Renderer doi thong bao sang dang JSON camelCase cua FE (clientview.Notification) —
// tiem tu app.go de payload push giong het frame WS `notification`.
type Renderer func(n *domain.Notification) map[string]any

type Options struct {
	Title        string
	Workers      int
	QueueSize    int
	MaxPerUser   int
	MaxFailures  int
	AllowedHosts []string
}

type Service struct {
	store  repository.Store
	sender Sender // nil = tat Web Push
	render Renderer
	opts   Options
	queue  chan job
	log    *slog.Logger

	// retryDelays: cho giua cac lan thu lai khi push service loi tam thoi.
	retryDelays []time.Duration
}

type job struct {
	n domain.Notification
}

// New: sender = nil thi service van dung duoc (Enabled() = false, moi thu la no-op).
func New(store repository.Store, sender Sender, render Renderer, opts Options) *Service {
	if opts.Workers <= 0 {
		opts.Workers = 4
	}
	if opts.QueueSize <= 0 {
		opts.QueueSize = 1000
	}
	if opts.MaxPerUser <= 0 {
		opts.MaxPerUser = 10
	}
	if opts.MaxFailures <= 0 {
		opts.MaxFailures = 5
	}
	if opts.Title == "" {
		opts.Title = "ABC Workspace"
	}
	return &Service{
		store: store, sender: sender, render: render, opts: opts,
		queue:       make(chan job, opts.QueueSize),
		log:         slog.Default().With("component", "webpush"),
		retryDelays: []time.Duration{2 * time.Second, 10 * time.Second},
	}
}

func (s *Service) Enabled() bool { return s.sender != nil }

// PublicKey: VAPID public key cho FE lam applicationServerKey ("" khi tat).
func (s *Service) PublicKey() string {
	if s.sender == nil {
		return ""
	}
	return s.sender.PublicKey()
}

var errDisabled = apperr.Invalid("push_disabled", "Web Push chua bat tren server (WEBPUSH_ENABLED=false)")

// ---------------- dang ky ----------------

type SubscribeInput struct {
	Endpoint  string
	P256dh    string
	Auth      string
	UserAgent string
	ExpiresAt *time.Time
}

// Subscribe luu (hoac lam moi) dang ky cua 1 trinh duyet cho userID. Goi lai moi lan
// mo app la dung: cung endpoint thi chi cap nhat. Moi user giu toi da MaxPerUser trinh duyet.
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, in SubscribeInput) (*domain.PushSubscription, error) {
	if !s.Enabled() {
		return nil, errDisabled
	}
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	if err := s.checkEndpoint(in.Endpoint); err != nil {
		return nil, err
	}
	if err := webpush.ValidateSubscriptionKeys(in.P256dh, in.Auth); err != nil {
		return nil, apperr.Invalid("invalid_push_keys", err.Error())
	}
	sub := &domain.PushSubscription{
		UserID: userID, Endpoint: in.Endpoint, P256dh: in.P256dh, Auth: in.Auth,
		UserAgent: truncate(in.UserAgent, 500), ExpiresAt: in.ExpiresAt,
	}
	if err := s.store.PushSubscriptions().Upsert(ctx, sub); err != nil {
		return nil, err
	}
	if n, err := s.store.PushSubscriptions().PruneUser(ctx, userID, s.opts.MaxPerUser); err != nil {
		s.log.Warn("don dang ky push cu that bai", "user_id", userID, "err", err)
	} else if n > 0 {
		s.log.Info("da xoa dang ky push cu vuot gioi han", "user_id", userID, "removed", n)
	}
	return sub, nil
}

// Unsubscribe go dang ky cua chinh userID (dang xuat / nguoi dung tat thong bao).
// Endpoint khong ton tai van tra OK (idempotent).
func (s *Service) Unsubscribe(ctx context.Context, userID uuid.UUID, endpoint string) (int64, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return 0, apperr.Invalid("invalid_endpoint", "Thieu endpoint")
	}
	return s.store.PushSubscriptions().DeleteByEndpoint(ctx, userID, endpoint)
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]domain.PushSubscription, error) {
	return s.store.PushSubscriptions().ListByUser(ctx, userID)
}

// checkEndpoint: chi nhan https toi push service da biet — server se POST toi URL
// nay nen khong cho tro vao mang noi bo (SSRF).
func (s *Service) checkEndpoint(endpoint string) error {
	if endpoint == "" || len(endpoint) > 2048 {
		return apperr.Invalid("invalid_endpoint", "endpoint rong hoac qua dai")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return apperr.Invalid("invalid_endpoint", "endpoint phai la URL https")
	}
	if !HostAllowed(u.Hostname(), s.opts.AllowedHosts) {
		return apperr.Invalid("push_host_not_allowed",
			"endpoint khong thuoc push service duoc phep (WEBPUSH_ALLOWED_HOSTS): "+u.Hostname())
	}
	return nil
}

// HostAllowed: host trung hoac la subdomain cua 1 phan tu trong allowed.
func HostAllowed(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range allowed {
		if host == a || strings.HasSuffix(host, "."+a) {
			return true
		}
	}
	return false
}

// ---------------- gui ----------------

// NotifyNotification dua thong bao vao hang doi gui push (khong chan). Hang doi day
// thi bo — nguoi dung van thay thong bao qua WS / chuong.
func (s *Service) NotifyNotification(n *domain.Notification) {
	if s.sender == nil || n == nil {
		return
	}
	select {
	case s.queue <- job{n: *n}:
	default:
		s.log.Warn("hang doi web push day, bo qua thong bao", "notification_id", n.ID, "user_id", n.UserID)
	}
}

// Run chay worker gui push den khi ctx huy. Thong bao con trong hang doi luc tat bi bo.
func (s *Service) Run(ctx context.Context) error {
	if s.sender == nil {
		return nil
	}
	var wg sync.WaitGroup
	for range s.opts.Workers {
		wg.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-s.queue:
					s.deliver(ctx, &j.n)
				}
			}
		})
	}
	s.log.Info("web push worker chay", "workers", s.opts.Workers, "queue", s.opts.QueueSize)
	wg.Wait()
	if left := len(s.queue); left > 0 {
		s.log.Warn("tat service, bo cac web push chua gui", "count", left)
	}
	return nil
}

// deliver gui 1 thong bao toi moi trinh duyet cua nguoi nhan.
func (s *Service) deliver(ctx context.Context, n *domain.Notification) {
	subs, err := s.store.PushSubscriptions().ListByUser(ctx, n.UserID)
	if err != nil {
		s.log.Warn("khong doc duoc dang ky push", "user_id", n.UserID, "err", err)
		return
	}
	if len(subs) == 0 {
		return
	}
	unread, err := s.store.Notifications().CountUnread(ctx, n.UserID)
	if err != nil {
		unread = -1 // FE bo qua badge khi < 0
	}
	payload, err := s.payload(n, unread)
	if err != nil {
		s.log.Warn("khong dung duoc payload push", "notification_id", n.ID, "err", err)
		return
	}
	for i := range subs {
		s.sendWithRetry(ctx, &subs[i], payload, n.ID.String())
	}
}

// DeliveryResult: ket qua gui toi 1 trinh duyet (tra ve cho API test).
type DeliveryResult struct {
	SubscriptionID uuid.UUID
	Host           string
	Status         int // 0 = khong co phan hoi HTTP (loi mang)
	OK             bool
	Removed        bool // dang ky da bi xoa (404/410, het han, loi qua nguong)
	Error          string
}

// sendWithRetry gui 1 payload toi 1 trinh duyet, thu lai khi loi tam thoi.
func (s *Service) sendWithRetry(ctx context.Context, sub *domain.PushSubscription, payload []byte, ref string) DeliveryResult {
	res := DeliveryResult{SubscriptionID: sub.ID, Host: hostOf(sub.Endpoint)}
	log := s.log.With("subscription_id", sub.ID, "user_id", sub.UserID, "host", res.Host, "ref", ref)

	if sub.ExpiresAt != nil && time.Now().After(*sub.ExpiresAt) {
		s.remove(ctx, sub, &res, "dang ky da het han (expirationTime)")
		return res
	}
	// Endpoint luu tu truoc khi doi WEBPUSH_ALLOWED_HOSTS cung phai qua lai bo loc.
	if err := s.checkEndpoint(sub.Endpoint); err != nil {
		s.remove(ctx, sub, &res, err.Error())
		return res
	}

	target := webpush.Target{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}
	for attempt := 0; ; attempt++ {
		r, err := s.sender.Send(ctx, target, payload)
		res.Status = r.Status
		switch {
		case err == nil && r.OK():
			res.OK, res.Error = true, ""
			if err := s.store.PushSubscriptions().MarkSuccess(ctx, sub.ID, time.Now().UTC()); err != nil {
				log.Warn("khong cap nhat duoc last_success_at", "err", err)
			}
			return res
		case err == nil && r.Gone():
			s.remove(ctx, sub, &res, "push service tra "+strconv.Itoa(r.Status)+" (dang ky het hieu luc)")
			return res
		}

		if err != nil {
			res.Error = err.Error()
		} else {
			res.Error = "push service tra " + strconv.Itoa(r.Status) + ": " + r.Body
		}
		retryable := err != nil || r.Retryable()
		if !retryable || attempt >= len(s.retryDelays) || ctx.Err() != nil {
			break
		}
		wait := s.retryDelays[attempt]
		if r.RetryAfter > 0 {
			wait = min(r.RetryAfter, time.Minute)
		}
		log.Info("gui web push loi tam thoi, thu lai", "status", r.Status, "err", res.Error, "wait", wait.String())
		select {
		case <-ctx.Done():
			return res
		case <-time.After(wait):
		}
	}

	count, ferr := s.store.PushSubscriptions().MarkFailure(ctx, sub.ID, truncate(res.Error, 400))
	if ferr != nil {
		log.Warn("khong ghi duoc loi push", "err", ferr)
	}
	log.Warn("gui web push that bai", "status", res.Status, "err", res.Error, "failure_count", count)
	if count >= s.opts.MaxFailures {
		s.remove(ctx, sub, &res, "loi lien tiep "+strconv.Itoa(count)+" lan")
	}
	return res
}

func (s *Service) remove(ctx context.Context, sub *domain.PushSubscription, res *DeliveryResult, reason string) {
	res.Removed, res.Error = true, reason
	if err := s.store.PushSubscriptions().Delete(ctx, sub.ID); err != nil {
		s.log.Warn("khong xoa duoc dang ky push", "subscription_id", sub.ID, "err", err)
		return
	}
	s.log.Info("da xoa dang ky push", "subscription_id", sub.ID, "user_id", sub.UserID,
		"host", hostOf(sub.Endpoint), "reason", reason)
}

// SendTest gui ngay (khong qua hang doi) 1 push thu toi moi trinh duyet cua userID.
func (s *Service) SendTest(ctx context.Context, userID uuid.UUID) ([]DeliveryResult, error) {
	if !s.Enabled() {
		return nil, errDisabled
	}
	subs, err := s.store.PushSubscriptions().ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	n := &domain.Notification{
		ID: uuid.New(), UserID: userID, CreatedAt: time.Now().UTC(),
		Text:    "Thông báo thử — Web Push đã hoạt động trên trình duyệt này.",
		Payload: domain.JSONMap{"kind": "push.test"},
	}
	payload, err := s.payload(n, -1)
	if err != nil {
		return nil, apperr.Internal("push_payload", "Khong dung duoc payload").Wrap(err)
	}
	out := make([]DeliveryResult, 0, len(subs))
	for i := range subs {
		out = append(out, s.sendWithRetry(ctx, &subs[i], payload, "test"))
	}
	return out, nil
}

// ---------------- payload ----------------

// Gioi han an toan cho plaintext: record 4096 byte tru phan dau ma hoa (RFC 8291).
const maxPayloadBytes = 3800

// bodyRunes: so ky tu toi da cua dong noi dung tren OS (OS cung tu cat).
const bodyRunes = 240

// Payload la JSON FE (service worker) nhan trong event `push`:
//
//	{ "type": "notification", "title": "...", "body": "...", "tag": "notif-<id>",
//	  "unreadNotifications": 3, "notification": { ...giong frame WS `notification`... } }
//
// Qua lon thi bo dan: payload rieng cua CMS -> chi giu id + vi tri.
func (s *Service) payload(n *domain.Notification, unread int64) ([]byte, error) {
	view := s.view(n)
	msg := map[string]any{
		"type":         "notification",
		"title":        s.opts.Title,
		"body":         truncate(n.Text, bodyRunes),
		"tag":          "notif-" + n.ID.String(),
		"createdAt":    n.CreatedAt,
		"notification": view,
	}
	if unread >= 0 {
		msg["unreadNotifications"] = unread
	}
	b, err := json.Marshal(msg)
	if err != nil || len(b) <= maxPayloadBytes {
		return b, err
	}
	delete(view, "payload")
	view["text"] = truncate(n.Text, bodyRunes)
	if b, err = json.Marshal(msg); err != nil || len(b) <= maxPayloadBytes {
		return b, err
	}
	slim := map[string]any{"id": n.ID.String()}
	for _, k := range []string{"messageId", "conversationId", "groupId", "threadRootId"} {
		if v, ok := view[k]; ok {
			slim[k] = v
		}
	}
	msg["notification"] = slim
	msg["body"] = truncate(n.Text, 120)
	if b, err = json.Marshal(msg); err != nil {
		return nil, err
	}
	if len(b) > maxPayloadBytes {
		return nil, errors.New("payload push van qua lon sau khi rut gon")
	}
	return b, nil
}

func (s *Service) view(n *domain.Notification) map[string]any {
	if s.render != nil {
		if v := s.render(n); v != nil {
			return v
		}
	}
	return map[string]any{"id": n.ID.String(), "text": n.Text, "createdAt": n.CreatedAt}
}

// ---------------- tien ich ----------------

// EndpointHost: chi phan host cua endpoint — dung khi ghi log / tra ra API
// (endpoint day du la URL bi mat: ai co no la gui duoc push).
func EndpointHost(endpoint string) string { return hostOf(endpoint) }

func hostOf(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil {
		return u.Hostname()
	}
	return ""
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
