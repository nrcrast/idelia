package overlay

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPlace(t *testing.T) {
	for _, c := range []struct {
		name, base, box string
		x, y            int
		want            string
	}{
		{"inside", "abcdef\nabcdef\nabcdef", "XY\nXY", 2, 1, "abcdef\nabXYef\nabXYef"},
		{"at the end", "abcdef", "XY", 4, 0, "abcdXY"},
		{"short line", "ab\nabcdef", "XY\nXY", 3, 0, "ab XY\nabcXYf"},
		{"below", "abc", "X\nX", 1, 0, "aXc"},
		{"above", "abc", "X\nY", 1, -1, "aYc"},
		{"wide at the left", "a日本語", "XY", 2, 0, "a XY 語"},
		{"wide in the box", "abcdef", "日", 1, 0, "a日def"},
		{"beside wide ones", "日本語x", "XY", 2, 0, "日XY語x"},
	} {
		if got := ansi.Strip(Place(c.base, c.box, c.x, c.y)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestColours(t *testing.T) {
	const red, blue = "\x1b[31m", "\x1b[34m"
	got := Place(red+"abcdef"+reset, blue+"XY"+reset, 2, 0)
	// The box doesn't get the colour from the left, and what is right of it
	// keeps its own.
	left, rest, _ := strings.Cut(got, blue+"XY")
	if !strings.HasPrefix(left, red+"ab") || !strings.HasSuffix(left, reset) {
		t.Errorf("%q", got)
	}
	if before, _, ok := strings.Cut(rest, "ef"); !ok || !strings.HasSuffix(before, red) {
		t.Errorf("%q", got)
	}
}
