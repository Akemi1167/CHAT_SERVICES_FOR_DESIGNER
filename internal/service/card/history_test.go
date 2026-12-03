package card

import (
	"testing"

	"github.com/abc-workspace/chat-service/internal/domain"
)

func TestActionLabel(t *testing.T) {
	c := parse(t)
	c["actions"] = []any{map[string]any{"action": "split_task", "label": "Chia task"}}

	cases := []struct {
		name   string
		card   domain.JSONMap
		action string
		want   string
	}{
		{"lay text cua nut", c, "accept_task", "Nhan task"},
		{"lay label khi khong co text", c, "split_task", "Chia task"},
		{"action khong co trong card => ten action", c, "pause", "pause"},
		{"card nil => ten action", nil, "accept_task", "accept_task"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := actionLabel(tc.card, tc.action); got != tc.want {
				t.Fatalf("actionLabel = %q, want %q", got, tc.want)
			}
		})
	}
}
