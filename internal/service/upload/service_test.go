package upload

import (
	"strings"
	"testing"

	"github.com/abc-workspace/chat-service/internal/config"
)

func split(s string) []string { return strings.Split(s, ",") }

func TestTypeAllowed(t *testing.T) {
	allowed, denied := split(config.DefaultUploadTypes), split(config.DefaultDeniedUploadTypes)
	ok := []string{"image/png", "image/jpeg", "video/mp4", "application/pdf",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "image/vnd.adobe.photoshop",
		"application/zip", "IMAGE/PNG; charset=binary"}
	bad := []string{"text/html", "image/svg+xml", "application/javascript", "application/x-msdownload", ""}
	for _, ct := range ok {
		if !TypeAllowed(ct, allowed, denied) {
			t.Errorf("%q phai duoc phep", ct)
		}
	}
	for _, ct := range bad {
		if TypeAllowed(ct, allowed, denied) {
			t.Errorf("%q phai bi chan", ct)
		}
	}
}

func TestKindOf(t *testing.T) {
	cases := map[string]string{"image/png": "image", "image/gif": "gif", "video/mp4": "video",
		"audio/mpeg": "audio", "application/pdf": "file", "image/vnd.adobe.photoshop": "file"}
	for ct, want := range cases {
		if got := KindOf(ct); got != want {
			t.Errorf("KindOf(%q) = %q, muon %q", ct, got, want)
		}
	}
}

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"Banner Tết 2027.png":             "banner_tet_2027.png",
		"../../etc/passwd":                "passwd",
		`C:\Users\a\Ảnh đẹp.JPG`:          "anh_dep.jpg",
		"":                                "file",
		"...":                             "file",
		"a<script>.html":                  "a_script_.html",
		strings.Repeat("x", 300) + ".psd": strings.Repeat("x", 96) + ".psd",
	}
	for in, want := range cases {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q, muon %q", in, got, want)
		}
	}
}
