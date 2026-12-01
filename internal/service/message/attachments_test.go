package message

import (
	"testing"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/pkg/apperr"
)

func TestAttachmentPolicyNormalize(t *testing.T) {
	p := AttachmentPolicy{AllowedHosts: []string{"cdn.example.com"}, MaxPerMessage: 2}

	got, err := p.Normalize([]domain.Attachment{
		{URL: " https://cdn.example.com/a.png ", MimeType: "IMAGE/PNG"},
		{URL: "https://img.cdn.example.com/b.mp4", Kind: "VIDEO"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].URL != "https://cdn.example.com/a.png" || got[0].Kind != "image" || got[0].MimeType != "image/png" {
		t.Errorf("chuan hoa sai: %+v", got[0])
	}
	if got[1].Kind != "video" {
		t.Errorf("kind sai: %q", got[1].Kind)
	}

	bad := map[string][]domain.Attachment{
		"invalid_attachment_url":      {{URL: "javascript:alert(1)"}},
		"attachment_host_not_allowed": {{URL: "https://evil.com/a.png"}},
		"too_many_attachments": {{URL: "https://cdn.example.com/1"}, {URL: "https://cdn.example.com/2"},
			{URL: "https://cdn.example.com/3"}},
	}
	for code, in := range bad {
		if _, err := p.Normalize(in); apperr.From(err).Code != code {
			t.Errorf("muon loi %s, nhan %v", code, err)
		}
	}
	// "evilcdn.example.com" khong phai subdomain cua cdn.example.com
	if _, err := p.Normalize([]domain.Attachment{{URL: "https://evilcdn.example.com/a"}}); err == nil {
		t.Error("evilcdn.example.com phai bi chan")
	}
	// Khong cau hinh host: chi chan scheme.
	if _, err := (AttachmentPolicy{}).Normalize([]domain.Attachment{{URL: "https://any.host/a"}}); err != nil {
		t.Errorf("khong gioi han host thi phai qua: %v", err)
	}
	if _, err := (AttachmentPolicy{}).Normalize([]domain.Attachment{{URL: "data:image/png;base64,AAA"}}); err == nil {
		t.Error("data: phai bi chan")
	}
}
