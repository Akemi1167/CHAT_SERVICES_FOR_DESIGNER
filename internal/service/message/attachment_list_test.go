package message

import (
	"slices"
	"testing"
)

func TestParseAttachmentKinds(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"all", nil},
		{"media", []string{"image", "gif", "video"}},
		{"file", []string{"file", "audio"}},
		{" Image , video,image ", []string{"image", "video"}},
		{"media,audio", []string{"image", "gif", "video", "audio"}},
	}
	for _, c := range cases {
		got, err := ParseAttachmentKinds(c.in)
		if err != nil {
			t.Fatalf("%q: loi %v", c.in, err)
		}
		if !slices.Equal(got, c.want) {
			t.Fatalf("%q: got %v, want %v", c.in, got, c.want)
		}
	}
	if _, err := ParseAttachmentKinds("pdf"); err == nil {
		t.Fatal("kind la phai tra loi")
	}
}
