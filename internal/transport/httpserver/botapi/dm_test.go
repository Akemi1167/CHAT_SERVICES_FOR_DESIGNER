package botapi

import (
	"testing"

	"github.com/abc-workspace/chat-service/internal/service/cmssync"
)

func TestDMPreview(t *testing.T) {
	cases := []struct{ text, bot, want string }{
		{"📌 Bạn được gán task [WEB-1](https://x/?group=a&message=b)\n• Tiêu đề: Banner", "Bot",
			"📌 Bạn được gán task WEB-1"},
		{"\n\n**⏰ Sắp tới hạn** `WEB-2`", "Bot", "⏰ Sắp tới hạn WEB-2"},
		{"• Người order: troly", "Bot", "Người order: troly"},
		{"", "Demo Bot", "Demo Bot"},
	}
	for _, c := range cases {
		if got := dmPreview(c.text, c.bot); got != c.want {
			t.Errorf("dmPreview(%q) = %q, muon %q", c.text, got, c.want)
		}
	}
}

func TestBotDMChatID(t *testing.T) {
	if got := cmssync.BotDMChatID(1, "u_106"); got != "dm_b_1_u_106" {
		t.Errorf("BotDMChatID = %q", got)
	}
}
