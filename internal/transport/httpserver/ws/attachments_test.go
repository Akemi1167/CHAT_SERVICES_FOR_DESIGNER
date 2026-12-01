package ws

import (
	"encoding/json"
	"testing"
)

// FE gui thang object `attachment` cua uploads/presign (camelCase) qua WS:
// mimeType / sizeBytes / durationMs khong duoc mat. snake_case (/ws) van chay.
func TestToDomainAttachmentsHaiKieuTen(t *testing.T) {
	var p sendMessagePayload
	body := `{"attachments":[
		{"kind":"image","url":"https://cdn/a.png","mimeType":"image/png","sizeBytes":100,"width":8,"height":6},
		{"kind":"video","url":"https://cdn/b.mp4","mime_type":"video/mp4","size_bytes":200,"duration_ms":3000},
		{"kind":"file","url":""}]}`
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	got := toDomainAttachments(p.Attachments)
	if len(got) != 2 {
		t.Fatalf("muon 2 tep (bo URL rong), nhan %d", len(got))
	}
	if got[0].MimeType != "image/png" || got[0].SizeBytes != 100 || got[0].Width != 8 {
		t.Errorf("camelCase bi mat: %+v", got[0])
	}
	if got[1].MimeType != "video/mp4" || got[1].SizeBytes != 200 || got[1].DurationMs != 3000 {
		t.Errorf("snake_case bi mat: %+v", got[1])
	}
}
