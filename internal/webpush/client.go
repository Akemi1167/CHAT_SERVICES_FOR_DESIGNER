// Package webpush gui Web Push (RFC 8030) toi push service cua trinh duyet:
// ma hoa payload (RFC 8291, aes128gcm) + ky VAPID (RFC 8292). Chi lo phan giao
// thuc; chon gui cho ai / xu ly ket qua nam o service/push.
package webpush

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"
)

// Target: dia chi + khoa cua 1 trinh duyet (lay tu PushSubscription.toJSON()).
type Target struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Result: phan hoi cua push service.
//
//	201/202     da nhan (chua chac da toi may — may offline thi giu toi TTL)
//	404 / 410   dang ky het han / nguoi dung tat quyen -> xoa
//	413         payload qua lon
//	429 / 5xx   tam thoi, thu lai (RetryAfter neu push service co gui)
type Result struct {
	Status     int
	RetryAfter time.Duration
	Body       string // toi da 256 byte dau, de ghi log
}

func (r Result) OK() bool { return r.Status >= 200 && r.Status < 300 }

// Gone: dang ky khong con dung duoc nua.
func (r Result) Gone() bool { return r.Status == http.StatusNotFound || r.Status == http.StatusGone }

// Retryable: loi tam thoi cua push service.
func (r Result) Retryable() bool {
	return r.Status == http.StatusTooManyRequests || r.Status >= 500
}

type Config struct {
	PublicKey  string
	PrivateKey string
	Subject    string // mailto:... hoac https://...
	TTL        time.Duration
	Urgency    string
	Timeout    time.Duration
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) (*Client, error) {
	if err := ValidateKeys(cfg.PublicKey, cfg.PrivateKey); err != nil {
		return nil, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: cfg.Timeout,
			// Khong theo redirect: endpoint da duoc kiem domain, redirect co the dan
			// request sang noi khac (SSRF).
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) PublicKey() string { return c.cfg.PublicKey }

// Send ma hoa payload va POST toi endpoint. err != nil = loi mang / ma hoa
// (khong co phan hoi HTTP); con lai doc Result.Status.
func (c *Client) Send(ctx context.Context, t Target, payload []byte) (Result, error) {
	resp, err := wp.SendNotificationWithContext(ctx, payload, &wp.Subscription{
		Endpoint: t.Endpoint,
		Keys:     wp.Keys{P256dh: t.P256dh, Auth: t.Auth},
	}, &wp.Options{
		HTTPClient: c.http,
		// Thu vien tu them "mailto:" neu khong phai https: -> bo tien to de khong bi lap.
		Subscriber:      strings.TrimPrefix(c.cfg.Subject, "mailto:"),
		VAPIDPublicKey:  c.cfg.PublicKey,
		VAPIDPrivateKey: c.cfg.PrivateKey,
		TTL:             int(c.cfg.TTL / time.Second),
		Urgency:         wp.Urgency(c.cfg.Urgency),
	})
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return Result{
		Status:     resp.StatusCode,
		RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		Body:       strings.TrimSpace(string(body)),
	}, nil
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// GenerateKeys sinh cap khoa VAPID moi (P-256, base64url khong padding).
func GenerateKeys() (publicKey, privateKey string, err error) {
	privateKey, publicKey, err = wp.GenerateVAPIDKeys()
	return publicKey, privateKey, err
}

// ValidateKeys kiem cap khoa VAPID: dung dinh dang va private khop public.
// Sai khoa thi moi lan gui deu bi push service tu choi — chan ngay luc khoi dong.
func ValidateKeys(publicKey, privateKey string) error {
	pub, err := decodeB64(publicKey)
	if err != nil || len(pub) != 65 || pub[0] != 0x04 {
		return errors.New("webpush: WEBPUSH_VAPID_PUBLIC_KEY khong hop le (can 65 byte P-256 uncompressed, base64url)")
	}
	priv, err := decodeB64(privateKey)
	if err != nil || len(priv) != 32 {
		return errors.New("webpush: WEBPUSH_VAPID_PRIVATE_KEY khong hop le (can 32 byte, base64url)")
	}
	key, err := ecdh.P256().NewPrivateKey(priv)
	if err != nil {
		return fmt.Errorf("webpush: WEBPUSH_VAPID_PRIVATE_KEY khong hop le: %w", err)
	}
	if string(key.PublicKey().Bytes()) != string(pub) {
		return errors.New("webpush: WEBPUSH_VAPID_PRIVATE_KEY khong khop WEBPUSH_VAPID_PUBLIC_KEY")
	}
	return nil
}

// ValidateSubscriptionKeys kiem khoa trinh duyet gui len: p256dh = diem P-256
// 65 byte, auth = 16 byte. Sai thi luc gui moi loi — chan tu luc dang ky.
func ValidateSubscriptionKeys(p256dh, auth string) error {
	pub, err := decodeB64(p256dh)
	if err != nil || len(pub) != 65 {
		return errors.New("keys.p256dh khong hop le")
	}
	if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return errors.New("keys.p256dh khong phai khoa P-256")
	}
	a, err := decodeB64(auth)
	if err != nil || len(a) != 16 {
		return errors.New("keys.auth khong hop le (can 16 byte)")
	}
	return nil
}

// decodeB64 nhan ca base64url lan base64 chuan, co hoac khong padding.
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}
