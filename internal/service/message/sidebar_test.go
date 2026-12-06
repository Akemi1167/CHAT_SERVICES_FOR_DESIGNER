package message

import (
	"slices"
	"testing"

	"github.com/abc-workspace/chat-service/internal/repository"
)

func TestParseSidebarKinds(t *testing.T) {
	g, th := repository.SidebarGroup, repository.SidebarThread
	cases := []struct {
		in   string
		want []repository.SidebarKind
	}{
		{"", nil},
		{"all", nil},
		{"group", []repository.SidebarKind{g}},
		{" Group , thread,group", []repository.SidebarKind{g, th}},
	}
	for _, c := range cases {
		got, err := ParseSidebarKinds(c.in)
		if err != nil {
			t.Fatalf("%q: loi %v", c.in, err)
		}
		if !slices.Equal(got, c.want) {
			t.Fatalf("%q: got %v, want %v", c.in, got, c.want)
		}
	}
	if _, err := ParseSidebarKinds("dm"); err == nil {
		t.Fatal("chatTypes la phai tra loi")
	}
}
