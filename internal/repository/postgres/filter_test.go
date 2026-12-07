package postgres

import (
	"testing"

	"github.com/abc-workspace/chat-service/internal/repository"
)

// Nguoi dung go "%" hay "_" trong o tim kiem khong duoc tro thanh ky tu dai dien
// cua LIKE (neu khong "%" se quet ca bang).
func TestEscapeLike(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Tet", "Tet"},
		{"100%", `100\%`},
		{"a_b", `a\_b`},
		{`c\d`, `c\\d`},
		{`%_\`, `\%\_\\`},
		{"", ""},
	}
	for _, c := range cases {
		if got := escapeLike(c.in); got != c.want {
			t.Errorf("escapeLike(%q) = %q, muon %q", c.in, got, c.want)
		}
	}
}

// types=group,dm phai giong het chatTypes=group truoc khi co dm (khong loc
// cms_info.type); chi chon 1 trong 2 moi tach nhom thuong / chat rieng voi bot.
func TestGroupTypeFilter(t *testing.T) {
	g, dm, th := repository.SidebarGroup, repository.SidebarDM, repository.SidebarThread
	notDM := " AND COALESCE(c.cms_info->>'type', '') <> 'dm'"
	onlyDM := " AND c.cms_info->>'type' = 'dm'"
	cases := []struct {
		name  string
		kinds []repository.SidebarKind
		want  string
	}{
		{"rong", nil, ""},
		{"chi thread", []repository.SidebarKind{th}, ""},
		{"group,dm = hanh vi cu", []repository.SidebarKind{g, dm}, ""},
		{"group,dm,thread", []repository.SidebarKind{g, dm, th}, ""},
		{"group", []repository.SidebarKind{g}, notDM},
		{"group,thread", []repository.SidebarKind{g, th}, notDM},
		{"dm", []repository.SidebarKind{dm}, onlyDM},
	}
	for _, c := range cases {
		if got := groupTypeFilter(c.kinds); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
