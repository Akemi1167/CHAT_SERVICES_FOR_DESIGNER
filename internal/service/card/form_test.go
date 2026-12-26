package card

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
)

func TestFormSubmitFields(t *testing.T) {
	actor := map[string]any{"id": "u_11"}
	base := SubmitFormInput{
		FormID: "create_task",
		Values: domain.JSONMap{"teamId": "27", "quantity": "2", "urgencyCode": "normal"},
	}

	t.Run("values chuyen nguyen, ke ca useAI", func(t *testing.T) {
		in := base
		in.Values = domain.JSONMap{"teamId": "27", "quantity": "2", "useAI": false}
		f := formSubmitFields(in, "b_1", "wg_1", actor)
		v := f["values"].(map[string]any)
		if v["quantity"] != "2" || v["useAI"] != false {
			t.Fatalf("values bi doi: %v", v)
		}
		if _, ok := f["ai"]; ok {
			t.Fatal("khong co field ai rieng")
		}
	})

	// 07/12/2026: o Nguoi nhan — co openId = CMS giao thang nguoi do; rong / khong gui = bot tu giao.
	// Chat chuyen nguyen ca chuoi rong, khong tu bo hay tu dien.
	t.Run("assigneeOpenId chuyen nguyen", func(t *testing.T) {
		for _, want := range []string{"local:c6816fc4-f523-46b3-8893-bd9b43e6abbc", ""} {
			in := base
			in.Values = domain.JSONMap{"teamId": "27", "assigneeOpenId": want}
			v := formSubmitFields(in, "b_1", "wg_1", actor)["values"].(map[string]any)
			if got, ok := v["assigneeOpenId"]; !ok || got != want {
				t.Fatalf("assigneeOpenId = %v (co=%v), muon %q", got, ok, want)
			}
		}
		v := formSubmitFields(base, "b_1", "wg_1", actor)["values"].(map[string]any)
		if _, ok := v["assigneeOpenId"]; ok {
			t.Fatal("FE khong gui thi Chat khong duoc tu them assigneeOpenId")
		}
	})

	// 24/12/2026: tep dinh kem upload qua CMS, Chat chi chuyen mang id (giu kieu so + thu tu).
	t.Run("attachmentIds chuyen nguyen", func(t *testing.T) {
		in := base
		in.Values = nil
		if err := json.Unmarshal([]byte(`{"teamId":"27","attachmentIds":[813,812]}`), &in.Values); err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(formSubmitFields(in, "b_1", "wg_1", actor)["values"])
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"attachmentIds":[813,812],"teamId":"27"}`; string(out) != want {
			t.Fatalf("values = %s, muon %s", out, want)
		}
	})

	t.Run("khong co thread", func(t *testing.T) {
		f := formSubmitFields(base, "b_1", "wg_1", actor)
		if _, ok := f["context"].(map[string]any)["threadRootId"]; ok {
			t.Fatal("khong co thread thi khong co threadRootId")
		}
	})

	t.Run("thread", func(t *testing.T) {
		in := base
		id := uuid.New()
		in.ThreadID = &id
		f := formSubmitFields(in, "b_1", "wg_1", actor)
		if f["context"].(map[string]any)["threadRootId"] != id.String() {
			t.Fatalf("context = %v", f["context"])
		}
	})
}
