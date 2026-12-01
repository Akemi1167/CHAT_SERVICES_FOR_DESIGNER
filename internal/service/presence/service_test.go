package presence

import (
	"testing"

	"github.com/abc-workspace/chat-service/internal/domain"
)

// CMS chi bao trang thai lam viec: "off" luon la OFF (ke ca khong ly do) —
// truoc day "off" khong ly do thanh offline nen mo web chat la mat.
func TestStatusFrom(t *testing.T) {
	cases := map[string]domain.Presence{
		"off": domain.PresenceOffDuty, "OFF": domain.PresenceOffDuty,
		"off_duty": domain.PresenceOffDuty, "leave": domain.PresenceOffDuty,
		"on": domain.PresenceOnline, "online": domain.PresenceOnline, "": domain.PresenceOnline,
	}
	for in, want := range cases {
		if got := statusFrom(in); got != want {
			t.Errorf("statusFrom(%q) = %q, muon %q", in, got, want)
		}
	}
}
