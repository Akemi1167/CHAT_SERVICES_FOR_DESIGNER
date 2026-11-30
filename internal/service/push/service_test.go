package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/repository"
	"github.com/abc-workspace/chat-service/internal/webpush"
)

// ---------------- gia lap ----------------

type memSubs struct {
	mu   sync.Mutex
	rows map[uuid.UUID]*domain.PushSubscription
	ok   int
}

func newMemSubs() *memSubs { return &memSubs{rows: map[uuid.UUID]*domain.PushSubscription{}} }

func (m *memSubs) Upsert(_ context.Context, s *domain.PushSubscription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.Endpoint == s.Endpoint {
			r.UserID, r.P256dh, r.Auth, r.FailureCount = s.UserID, s.P256dh, s.Auth, 0
			r.UpdatedAt = time.Now()
			*s = *r
			return nil
		}
	}
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	s.CreatedAt, s.UpdatedAt = time.Now(), time.Now()
	cp := *s
	m.rows[s.ID] = &cp
	return nil
}

func (m *memSubs) ListByUser(_ context.Context, userID uuid.UUID) ([]domain.PushSubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.PushSubscription
	for _, r := range m.rows {
		if r.UserID == userID {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (m *memSubs) DeleteByEndpoint(_ context.Context, userID uuid.UUID, endpoint string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.rows {
		if r.UserID == userID && r.Endpoint == endpoint {
			delete(m.rows, id)
			return 1, nil
		}
	}
	return 0, nil
}

func (m *memSubs) Delete(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rows, id)
	return nil
}

func (m *memSubs) PruneUser(context.Context, uuid.UUID, int) (int64, error) { return 0, nil }

func (m *memSubs) MarkSuccess(_ context.Context, id uuid.UUID, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ok++
	if r, ok := m.rows[id]; ok {
		r.FailureCount, r.LastSuccessAt = 0, &at
	}
	return nil
}

func (m *memSubs) MarkFailure(_ context.Context, id uuid.UUID, msg string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return 0, nil
	}
	r.FailureCount++
	r.LastError = msg
	return r.FailureCount, nil
}

func (m *memSubs) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.rows)
}

type memNotifs struct {
	repository.NotificationRepository
}

func (memNotifs) CountUnread(context.Context, uuid.UUID) (int64, error) { return 3, nil }

type store struct {
	repository.Store
	subs *memSubs
}

func (s store) PushSubscriptions() repository.PushSubscriptionRepository { return s.subs }
func (s store) Notifications() repository.NotificationRepository         { return memNotifs{} }

// fakeSender tra lan luot cac status trong script (het script thi tra 201).
type fakeSender struct {
	mu       sync.Mutex
	script   []int
	calls    int
	payloads [][]byte
}

func (f *fakeSender) PublicKey() string { return "BPUBLIC" }

func (f *fakeSender) Send(_ context.Context, _ webpush.Target, payload []byte) (webpush.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.payloads = append(f.payloads, payload)
	status := 201
	if len(f.script) > 0 {
		status, f.script = f.script[0], f.script[1:]
	}
	return webpush.Result{Status: status}, nil
}

func newSvc(t *testing.T, sender Sender) (*Service, *memSubs) {
	t.Helper()
	subs := newMemSubs()
	svc := New(store{subs: subs}, sender, nil, Options{
		MaxFailures: 2, AllowedHosts: []string{"fcm.googleapis.com", "push.apple.com"},
	})
	svc.retryDelays = []time.Duration{0, 0}
	return svc, subs
}

func validKeys(t *testing.T) (string, string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(auth)
}

func subscribe(t *testing.T, svc *Service, user uuid.UUID, endpoint string) *domain.PushSubscription {
	t.Helper()
	p, a := validKeys(t)
	s, err := svc.Subscribe(context.Background(), user, SubscribeInput{Endpoint: endpoint, P256dh: p, Auth: a})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return s
}

// ---------------- test ----------------

func TestSubscribeValidation(t *testing.T) {
	svc, _ := newSvc(t, &fakeSender{})
	p, a := validKeys(t)
	user := uuid.New()
	cases := map[string]struct {
		endpoint, p256dh, auth, code string
	}{
		"http":          {"http://fcm.googleapis.com/fcm/send/x", p, a, "invalid_endpoint"},
		"host la":       {"https://evil.example.com/x", p, a, "push_host_not_allowed"},
		"host gia dang": {"https://fcm.googleapis.com.evil.com/x", p, a, "push_host_not_allowed"},
		"noi bo":        {"https://10.0.0.1/x", p, a, "push_host_not_allowed"},
		"co user:pass":  {"https://u:p@fcm.googleapis.com/x", p, a, "invalid_endpoint"},
		"khoa sai":      {"https://fcm.googleapis.com/fcm/send/x", "abc", a, "invalid_push_keys"},
		"auth sai":      {"https://fcm.googleapis.com/fcm/send/x", p, "abc", "invalid_push_keys"},
		"endpoint rong": {"", p, a, "invalid_endpoint"},
	}
	for name, c := range cases {
		_, err := svc.Subscribe(context.Background(), user, SubscribeInput{Endpoint: c.endpoint, P256dh: c.p256dh, Auth: c.auth})
		if got := apperr.From(err).Code; got != c.code {
			t.Errorf("%s: code = %q, muon %q (err %v)", name, got, c.code, err)
		}
	}
	// Subdomain cua host duoc phep (Safari: web.push.apple.com).
	subscribe(t, svc, user, "https://web.push.apple.com/abc")
}

func TestSubscribeDisabled(t *testing.T) {
	svc := New(store{subs: newMemSubs()}, nil, nil, Options{})
	if svc.Enabled() || svc.PublicKey() != "" {
		t.Fatal("sender nil => tat")
	}
	_, err := svc.Subscribe(context.Background(), uuid.New(), SubscribeInput{})
	if apperr.From(err).Code != "push_disabled" {
		t.Fatalf("err = %v", err)
	}
	svc.NotifyNotification(&domain.Notification{ID: uuid.New()}) // khong panic, khong chan
}

func TestSubscribeSameEndpointMovesToNewUser(t *testing.T) {
	svc, subs := newSvc(t, &fakeSender{})
	ep := "https://fcm.googleapis.com/fcm/send/same"
	a, b := uuid.New(), uuid.New()
	subscribe(t, svc, a, ep)
	subscribe(t, svc, b, ep)
	if subs.count() != 1 {
		t.Fatalf("cung endpoint phai la 1 dong, co %d", subs.count())
	}
	if l, _ := svc.List(context.Background(), a); len(l) != 0 {
		t.Fatal("user cu khong con nhan push tren trinh duyet nay")
	}
	if n, _ := svc.Unsubscribe(context.Background(), a, ep); n != 0 {
		t.Fatal("user cu khong duoc go dang ky cua user moi")
	}
}

func TestDeliverOutcomes(t *testing.T) {
	user := uuid.New()
	n := &domain.Notification{ID: uuid.New(), UserID: user, Text: "Có việc mới", CreatedAt: time.Now()}

	t.Run("201 thanh cong", func(t *testing.T) {
		sender := &fakeSender{}
		svc, subs := newSvc(t, sender)
		subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
		svc.deliver(context.Background(), n)
		if sender.calls != 1 || subs.ok != 1 {
			t.Fatalf("calls=%d ok=%d", sender.calls, subs.ok)
		}
	})
	t.Run("410 xoa dang ky", func(t *testing.T) {
		sender := &fakeSender{script: []int{410}}
		svc, subs := newSvc(t, sender)
		subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
		svc.deliver(context.Background(), n)
		if subs.count() != 0 || sender.calls != 1 {
			t.Fatalf("410 phai xoa ngay, khong thu lai: rows=%d calls=%d", subs.count(), sender.calls)
		}
	})
	t.Run("503 roi 201: thu lai", func(t *testing.T) {
		sender := &fakeSender{script: []int{503, 429, 201}}
		svc, subs := newSvc(t, sender)
		subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
		svc.deliver(context.Background(), n)
		if sender.calls != 3 || subs.ok != 1 {
			t.Fatalf("calls=%d ok=%d", sender.calls, subs.ok)
		}
	})
	t.Run("400 lien tiep: dem loi roi xoa o nguong", func(t *testing.T) {
		sender := &fakeSender{script: []int{400, 400}}
		svc, subs := newSvc(t, sender)
		subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
		svc.deliver(context.Background(), n)
		if subs.count() != 1 || sender.calls != 1 {
			t.Fatalf("400 khong thu lai, chua toi nguong: rows=%d calls=%d", subs.count(), sender.calls)
		}
		svc.deliver(context.Background(), n)
		if subs.count() != 0 {
			t.Fatal("MaxFailures=2: lan loi thu 2 phai xoa")
		}
	})
	t.Run("het han khong gui", func(t *testing.T) {
		sender := &fakeSender{}
		svc, subs := newSvc(t, sender)
		s := subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
		past := time.Now().Add(-time.Hour)
		subs.rows[s.ID].ExpiresAt = &past
		svc.deliver(context.Background(), n)
		if sender.calls != 0 || subs.count() != 0 {
			t.Fatalf("calls=%d rows=%d", sender.calls, subs.count())
		}
	})
}

func TestPayloadShape(t *testing.T) {
	sender := &fakeSender{}
	svc, _ := newSvc(t, sender)
	svc.render = func(n *domain.Notification) map[string]any {
		return map[string]any{"id": n.ID.String(), "text": n.Text, "groupId": "wg_1",
			"payload": map[string]any(n.Payload)}
	}
	user := uuid.New()
	subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
	n := &domain.Notification{ID: uuid.New(), UserID: user, Text: "An nhắc đến bạn", CreatedAt: time.Now(),
		Payload: domain.JSONMap{"kind": "mention"}}
	svc.deliver(context.Background(), n)

	var got map[string]any
	if err := json.Unmarshal(sender.payloads[0], &got); err != nil {
		t.Fatal(err)
	}
	if got["type"] != "notification" || got["body"] != "An nhắc đến bạn" || got["tag"] != "notif-"+n.ID.String() ||
		got["unreadNotifications"] != float64(3) {
		t.Fatalf("payload = %v", got)
	}
	view := got["notification"].(map[string]any)
	if view["groupId"] != "wg_1" || view["payload"].(map[string]any)["kind"] != "mention" {
		t.Fatalf("notification view = %v", view)
	}
}

func TestPayloadShrinksWhenTooLarge(t *testing.T) {
	svc, _ := newSvc(t, &fakeSender{})
	svc.render = func(n *domain.Notification) map[string]any {
		return map[string]any{"id": n.ID.String(), "text": n.Text, "messageId": "m1", "threadRootId": "r1",
			"payload": map[string]any(n.Payload)}
	}
	n := &domain.Notification{ID: uuid.New(), Text: strings.Repeat("dài ", 3000),
		Payload: domain.JSONMap{"blob": strings.Repeat("x", 10000)}}
	b, err := svc.payload(n, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > maxPayloadBytes {
		t.Fatalf("payload %d byte > %d", len(b), maxPayloadBytes)
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	view := got["notification"].(map[string]any)
	if view["id"] != n.ID.String() || view["threadRootId"] != "r1" || view["payload"] != nil {
		t.Fatalf("rut gon phai giu id + vi tri, bo payload: %v", view)
	}
}

func TestNotifyNotificationNeverBlocks(t *testing.T) {
	svc := New(store{subs: newMemSubs()}, &fakeSender{}, nil, Options{QueueSize: 1})
	done := make(chan struct{})
	go func() {
		for range 5 {
			svc.NotifyNotification(&domain.Notification{ID: uuid.New()})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("hang doi day khong duoc chan nguoi goi")
	}
}

func TestRunDeliversQueued(t *testing.T) {
	sender := &fakeSender{}
	svc, _ := newSvc(t, sender)
	user := uuid.New()
	subscribe(t, svc, user, "https://fcm.googleapis.com/fcm/send/a")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = svc.Run(ctx); close(done) }()
	svc.NotifyNotification(&domain.Notification{ID: uuid.New(), UserID: user, Text: "x"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		sender.mu.Lock()
		c := sender.calls
		sender.mu.Unlock()
		if c == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker khong gui")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestHostAllowed(t *testing.T) {
	allowed := []string{"fcm.googleapis.com", "notify.windows.com"}
	for host, want := range map[string]bool{
		"fcm.googleapis.com":             true,
		"FCM.googleapis.com.":            true,
		"wns2-par02p.notify.windows.com": true,
		"googleapis.com":                 false,
		"xfcm.googleapis.com":            false,
		"fcm.googleapis.com.evil.com":    false,
	} {
		if got := HostAllowed(host, allowed); got != want {
			t.Errorf("%s: %v, muon %v", host, got, want)
		}
	}
}
