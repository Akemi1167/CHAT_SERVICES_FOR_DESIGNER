package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGenerateAndValidateKeys(t *testing.T) {
	pub, priv, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKeys(pub, priv); err != nil {
		t.Fatalf("khoa vua sinh phai hop le: %v", err)
	}
	pub2, _, _ := GenerateKeys()
	if err := ValidateKeys(pub2, priv); err == nil {
		t.Fatal("private khong khop public phai bao loi")
	}
	if err := ValidateKeys("abc", priv); err == nil {
		t.Fatal("public sai dinh dang phai bao loi")
	}
	if _, err := New(Config{PublicKey: pub2, PrivateKey: priv}); err == nil {
		t.Fatal("New phai tu choi cap khoa khong khop")
	}
}

func TestValidateSubscriptionKeys(t *testing.T) {
	p256dh, auth, _ := browserKeys(t)
	if err := ValidateSubscriptionKeys(p256dh, auth); err != nil {
		t.Fatalf("khoa trinh duyet hop le: %v", err)
	}
	if err := ValidateSubscriptionKeys(p256dh, "c2hvcnQ"); err == nil {
		t.Fatal("auth ngan phai bao loi")
	}
	bad := make([]byte, 65)
	bad[0] = 4
	if err := ValidateSubscriptionKeys(base64.RawURLEncoding.EncodeToString(bad), auth); err == nil {
		t.Fatal("p256dh khong nam tren duong cong phai bao loi")
	}
}

// TestSendRoundTrip: dong vai push service + trinh duyet — giai ma payload theo
// RFC 8291 va kiem chu ky VAPID (RFC 8292) bang public key cua server.
func TestSendRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	p256dh, auth, uaPriv := browserKeys(t)

	var gotBody []byte
	var gotHeader http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	c, err := New(Config{PublicKey: pub, PrivateKey: priv, Subject: "mailto:ops@example.com",
		TTL: time.Hour, Urgency: "high"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte(`{"type":"notification","body":"Xin chào 👋"}`)
	res, err := c.Send(context.Background(), Target{Endpoint: srv.URL + "/push/abc", P256dh: p256dh, Auth: auth}, payload)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() || res.Status != http.StatusCreated {
		t.Fatalf("status = %d", res.Status)
	}

	if gotHeader.Get("Content-Encoding") != "aes128gcm" || gotHeader.Get("TTL") != "3600" || gotHeader.Get("Urgency") != "high" {
		t.Fatalf("header sai: %v", gotHeader)
	}
	checkVAPID(t, gotHeader.Get("Authorization"), pub, srv.URL)

	plain := decrypt(t, gotBody, uaPriv, auth)
	if !bytes.Equal(plain, payload) {
		t.Fatalf("giai ma ra %q, muon %q", plain, payload)
	}
}

func TestResultClassify(t *testing.T) {
	cases := []struct {
		status          int
		ok, gone, retry bool
	}{
		{201, true, false, false}, {404, false, true, false}, {410, false, true, false},
		{429, false, false, true}, {503, false, false, true}, {400, false, false, false}, {413, false, false, false},
	}
	for _, c := range cases {
		r := Result{Status: c.status}
		if r.OK() != c.ok || r.Gone() != c.gone || r.Retryable() != c.retry {
			t.Errorf("status %d: ok=%v gone=%v retry=%v", c.status, r.OK(), r.Gone(), r.Retryable())
		}
	}
	if d := parseRetryAfter("7"); d != 7*time.Second {
		t.Errorf("Retry-After 7 -> %v", d)
	}
}

func TestSendDoesNotFollowRedirect(t *testing.T) {
	pub, priv, _ := GenerateKeys()
	p256dh, auth, _ := browserKeys(t)
	hit := false
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer inner.Close()
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inner.URL, http.StatusTemporaryRedirect)
	}))
	defer outer.Close()
	c, _ := New(Config{PublicKey: pub, PrivateKey: priv, Subject: "mailto:a@b.c", TTL: time.Minute})
	res, err := c.Send(context.Background(), Target{Endpoint: outer.URL, P256dh: p256dh, Auth: auth}, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	if hit || res.Status != http.StatusTemporaryRedirect {
		t.Fatalf("khong duoc theo redirect: hit=%v status=%d", hit, res.Status)
	}
}

// ---------------- dong vai trinh duyet ----------------

func browserKeys(t *testing.T) (p256dh, auth string, priv *ecdh.PrivateKey) {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	return base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		base64.RawURLEncoding.EncodeToString(secret), priv
}

// decrypt giai ma 1 record aes128gcm theo RFC 8291 §3.4 / RFC 8188.
func decrypt(t *testing.T, body []byte, uaPriv *ecdh.PrivateKey, authB64 string) []byte {
	t.Helper()
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	idLen := int(body[20])
	asPubBytes := body[21 : 21+idLen]
	ciphertext := body[21+idLen:]
	if len(ciphertext) > int(rs) {
		t.Fatalf("chi ho tro 1 record: len=%d rs=%d", len(ciphertext), rs)
	}
	authSecret, _ := base64.RawURLEncoding.DecodeString(authB64)

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}
	keyInfo := "WebPush: info\x00" + string(uaPriv.PublicKey().Bytes()) + string(asPubBytes)
	ikm, err := hkdf.Key(sha256.New, shared, authSecret, keyInfo, 32)
	if err != nil {
		t.Fatal(err)
	}
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("giai ma that bai: %v", err)
	}
	// Bo padding: <du lieu> 0x02 0x00...
	i := len(plain) - 1
	for i >= 0 && plain[i] == 0 {
		i--
	}
	if i < 0 || plain[i] != 0x02 {
		t.Fatalf("thieu dau phan cach record cuoi")
	}
	return plain[:i]
}

func checkVAPID(t *testing.T, header, pub, endpoint string) {
	t.Helper()
	if !strings.HasPrefix(header, "vapid t=") {
		t.Fatalf("Authorization = %q", header)
	}
	parts := strings.SplitN(strings.TrimPrefix(header, "vapid t="), ", k=", 2)
	if len(parts) != 2 || parts[1] != strings.TrimRight(pub, "=") {
		t.Fatalf("k= phai la public key VAPID: %q", header)
	}
	pubBytes, _ := base64.RawURLEncoding.DecodeString(parts[1])
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), pubBytes)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := jwt.Parse(parts[0], func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"ES256"}))
	if err != nil {
		t.Fatalf("chu ky VAPID sai: %v", err)
	}
	claims := tok.Claims.(jwt.MapClaims)
	if claims["sub"] != "mailto:ops@example.com" {
		t.Fatalf("sub = %v (khong duoc lap mailto:)", claims["sub"])
	}
	if claims["aud"] != endpoint {
		t.Fatalf("aud = %v, muon %s", claims["aud"], endpoint)
	}
}
