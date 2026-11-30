package clientapi

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
	"github.com/abc-workspace/chat-service/internal/service/push"
)

// ---------------- Web Push ----------------
//
// Luong FE (chi tiet: docs/frontend.md#web-push):
//  1. bootstrap.push / GET /push/config -> {enabled, publicKey}
//  2. dang ky service worker, Notification.requestPermission()
//  3. pushManager.subscribe({userVisibleOnly: true, applicationServerKey: publicKey})
//  4. POST /push/subscribe voi nguyen subscription.toJSON() — goi lai MOI lan mo app
//  5. dang xuat: POST /push/unsubscribe {endpoint} roi subscription.unsubscribe()

func (h *Handler) pushConfigView() fiber.Map {
	if h.push == nil {
		return fiber.Map{"enabled": false, "publicKey": ""}
	}
	return fiber.Map{"enabled": h.push.Enabled(), "publicKey": h.push.PublicKey()}
}

// PushConfig: GET /push/config.
func (h *Handler) PushConfig(c *fiber.Ctx) error {
	if _, err := h.currentUser(c); err != nil {
		return fail(c, err)
	}
	return ok(c, h.pushConfigView())
}

// pushSubscribeReq = dung dang PushSubscription.toJSON() cua trinh duyet.
type pushSubscribeReq struct {
	Endpoint       string `json:"endpoint"`
	ExpirationTime *int64 `json:"expirationTime"` // epoch ms, thuong null
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// PushSubscribe: POST /push/subscribe — luu / lam moi dang ky cua trinh duyet nay.
func (h *Handler) PushSubscribe(c *fiber.Ctx) error {
	me, err := h.currentUser(c)
	if err != nil {
		return fail(c, err)
	}
	if h.push == nil {
		return fail(c, apperr.Invalid("push_disabled", "Web Push chua bat tren server"))
	}
	var req pushSubscribeReq
	if err := c.BodyParser(&req); err != nil {
		return fail(c, apperr.Invalid("invalid_body", "Body khong hop le"))
	}
	var expires *time.Time
	if req.ExpirationTime != nil && *req.ExpirationTime > 0 {
		t := time.UnixMilli(*req.ExpirationTime).UTC()
		expires = &t
	}
	sub, err := h.push.Subscribe(c.UserContext(), me.ID, push.SubscribeInput{
		Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth,
		UserAgent: string(c.Request().Header.UserAgent()), ExpiresAt: expires,
	})
	if err != nil {
		return fail(c, err)
	}
	return ok(c, fiber.Map{"subscription": pushSubView(sub)})
}

type pushUnsubscribeReq struct {
	Endpoint string `json:"endpoint"`
}

// PushUnsubscribe: POST /push/unsubscribe {endpoint} — chi go dang ky cua chinh minh.
func (h *Handler) PushUnsubscribe(c *fiber.Ctx) error {
	me, err := h.currentUser(c)
	if err != nil {
		return fail(c, err)
	}
	if h.push == nil {
		return ok(c, fiber.Map{"removed": 0})
	}
	var req pushUnsubscribeReq
	if err := c.BodyParser(&req); err != nil {
		return fail(c, apperr.Invalid("invalid_body", "Body khong hop le"))
	}
	n, err := h.push.Unsubscribe(c.UserContext(), me.ID, req.Endpoint)
	if err != nil {
		return fail(c, err)
	}
	return ok(c, fiber.Map{"removed": n})
}

// ListPushSubscriptions: GET /push/subscriptions — cac trinh duyet dang nhan push.
// Khong tra endpoint day du (la URL bi mat, ai co la gui duoc push), chi host.
func (h *Handler) ListPushSubscriptions(c *fiber.Ctx) error {
	me, err := h.currentUser(c)
	if err != nil {
		return fail(c, err)
	}
	if h.push == nil {
		return ok(c, fiber.Map{"subscriptions": []fiber.Map{}})
	}
	subs, err := h.push.List(c.UserContext(), me.ID)
	if err != nil {
		return fail(c, err)
	}
	out := make([]fiber.Map, 0, len(subs))
	for i := range subs {
		out = append(out, pushSubView(&subs[i]))
	}
	return ok(c, fiber.Map{"subscriptions": out})
}

// PushTest: POST /push/test — gui ngay 1 push thu toi moi trinh duyet cua minh,
// tra ket qua tung cai (de FE / QA kiem tra cau hinh).
func (h *Handler) PushTest(c *fiber.Ctx) error {
	me, err := h.currentUser(c)
	if err != nil {
		return fail(c, err)
	}
	if h.push == nil {
		return fail(c, apperr.Invalid("push_disabled", "Web Push chua bat tren server"))
	}
	results, err := h.push.SendTest(c.UserContext(), me.ID)
	if err != nil {
		return fail(c, err)
	}
	out := make([]fiber.Map, 0, len(results))
	sent := 0
	for _, r := range results {
		if r.OK {
			sent++
		}
		out = append(out, fiber.Map{
			"subscriptionId": r.SubscriptionID.String(),
			"host":           r.Host,
			"status":         r.Status,
			"ok":             r.OK,
			"removed":        r.Removed,
			"error":          r.Error,
		})
	}
	return ok(c, fiber.Map{"sent": sent, "total": len(results), "results": out})
}

func pushSubView(s *domain.PushSubscription) fiber.Map {
	return fiber.Map{
		"id":            s.ID.String(),
		"host":          push.EndpointHost(s.Endpoint),
		"userAgent":     s.UserAgent,
		"expiresAt":     s.ExpiresAt,
		"failureCount":  s.FailureCount,
		"lastError":     s.LastError,
		"lastSuccessAt": s.LastSuccessAt,
		"createdAt":     s.CreatedAt,
		"updatedAt":     s.UpdatedAt,
	}
}
