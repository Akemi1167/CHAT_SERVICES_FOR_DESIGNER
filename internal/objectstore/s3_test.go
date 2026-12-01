package objectstore

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPresignPutKyContentTypeVaContentLength(t *testing.T) {
	c, err := New(Config{
		Endpoint: "http://localhost:9000", Region: "us-east-1", Bucket: "chat",
		AccessKeyID: "AKID", SecretAccessKey: "SECRET", ForcePathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.PresignPut(context.Background(), "chat/a/b.png", "image/png", 1234, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(p.URL)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "localhost:9000" || u.Path != "/chat/chat/a/b.png" {
		t.Errorf("URL sai: %s", p.URL)
	}
	q := u.Query()
	if q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Expires") != "300" {
		t.Errorf("thieu chu ky / han: %s", p.URL)
	}
	signed := q.Get("X-Amz-SignedHeaders")
	for _, h := range []string{"content-length", "content-type", "host"} {
		if !strings.Contains(signed, h) {
			t.Errorf("SignedHeaders %q thieu %s", signed, h)
		}
	}
	if p.Method != "PUT" || p.Headers["Content-Type"] != "image/png" {
		t.Errorf("method / headers sai: %s %v", p.Method, p.Headers)
	}
	if _, ok := p.Headers["Content-Length"]; ok {
		t.Error("khong tra Content-Length cho FE (trinh duyet tu dat)")
	}
}

func TestPublicURL(t *testing.T) {
	cases := []struct {
		cfg  Config
		want string
	}{
		{Config{Region: "ap-southeast-1", Bucket: "b"}, "https://b.s3.ap-southeast-1.amazonaws.com/chat/x%20y.png"},
		{Config{Endpoint: "http://minio:9000", Bucket: "b", ForcePathStyle: true}, "http://minio:9000/b/chat/x%20y.png"},
		{Config{Endpoint: "https://s3.example.com", Bucket: "b"}, "https://b.s3.example.com/chat/x%20y.png"},
		{Config{Bucket: "b", PublicBaseURL: "https://cdn.example.com/files/"}, "https://cdn.example.com/files/chat/x%20y.png"},
	}
	for _, tc := range cases {
		tc.cfg.AccessKeyID, tc.cfg.SecretAccessKey = "a", "s"
		c, err := New(tc.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.PublicURL("chat/x y.png"); got != tc.want {
			t.Errorf("PublicURL = %s, muon %s", got, tc.want)
		}
	}
}
