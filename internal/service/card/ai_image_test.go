package card

import (
	"encoding/json"
	"testing"

	"github.com/abc-workspace/chat-service/internal/cms"
	"github.com/abc-workspace/chat-service/internal/domain"
)

// Card anh AI da xong (CMS 24/12/2026, CHAT_SERVICE_UI_API.md 3.7).
const aiImageCard = `{
  "schema": "abc.card/v1",
  "header": {"code": "WEB-20261202-0007", "kind": "AI", "title": "Anh tham khao AI",
             "status": {"text": "Xong", "tone": "success"}},
  "visibleTo": null,
  "elements": [
    {"type": "progress", "state": "done", "text": "Da tao anh"},
    {"type": "image", "url": "https://s3.example.com/a.png", "width": 1200, "height": 628},
    {"type": "actions", "items": [{
      "action": "edit_ai_image", "label": "Yeu cau sua anh", "placement": "secondary",
      "visibleTo": ["u_67", "u_68"],
      "form": {"title": "Yeu cau sua anh", "submitLabel": "Gui AI sua", "fields": [
        {"name": "instruction", "type": "textarea", "required": true, "maxLength": 1000},
        {"name": "attachmentIds", "type": "attachments", "required": false, "maxFiles": 3,
         "mimes": ["image/jpeg", "image/png", "image/webp"]}
      ]}
    }]}
  ]
}`

func TestEditAIImageAction(t *testing.T) {
	var c domain.JSONMap
	if err := json.Unmarshal([]byte(aiImageCard), &c); err != nil {
		t.Fatal(err)
	}

	// Nguoi order / nguoi nhan: bam duoc, form (attachments, maxLength) giu nguyen.
	for _, actor := range []string{"u_67", "u_68"} {
		if !CanAct(c, "edit_ai_image", actor) {
			t.Errorf("%s phai bam duoc edit_ai_image", actor)
		}
		got, _ := json.Marshal(FilterForViewer(c, actor))
		want, _ := json.Marshal(c)
		if string(got) != string(want) {
			t.Errorf("%s: card bi sua:\n got %s\nwant %s", actor, got, want)
		}
	}

	// Nguoi khac: khong co nut nhung van thay tien do + anh.
	if CanAct(c, "edit_ai_image", "u_99") {
		t.Error("u_99 khong duoc bam edit_ai_image")
	}
	view := FilterForViewer(c, "u_99")
	for _, typ := range []string{"progress", "image"} {
		if elementByType(t, view, typ) == nil {
			t.Errorf("u_99 mat phan tu %s", typ)
		}
	}
}

func TestAccepted(t *testing.T) {
	cases := []struct {
		name string
		resp cms.WebhookResponse
		want bool
	}{
		{"thanh cong", cms.WebhookResponse{OK: true, Toast: &cms.Toast{Type: "success"}}, true},
		{"khong co toast", cms.WebhookResponse{OK: true}, true},
		{"toast info", cms.WebhookResponse{OK: true, Toast: &cms.Toast{Type: "info"}}, true},
		{"tu choi nghiep vu", cms.WebhookResponse{OK: true, Toast: &cms.Toast{Type: "error"}}, false},
		{"ok=false", cms.WebhookResponse{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := accepted(&tc.resp); got != tc.want {
				t.Fatalf("accepted = %v, muon %v", got, tc.want)
			}
		})
	}
}
