package theme

import (
	"reflect"
	"strings"
	"testing"
)

func TestGetFallsBackToDefault(t *testing.T) {
	th, ok := Get("does-not-exist")
	if ok || th.Name != DefaultName {
		t.Fatalf("got %q ok=%v, want default fallback", th.Name, ok)
	}
}

func TestBuiltinsComplete(t *testing.T) {
	if len(Names()) < 2 {
		t.Fatalf("want at least two built-in themes, got %v", Names())
	}
	for _, n := range Names() {
		th, ok := Get(n)
		if !ok {
			t.Fatalf("Get(%q) not found", n)
		}
		slots := []any{th.Fg, th.Muted, th.Accent, th.Border, th.FocusBorder, th.SelectedFg, th.SelectedBg,
			th.Marked, th.Success, th.Warning, th.Error, th.TabActiveFg, th.TabActiveBg, th.TabInactiveFg,
			th.GradientStart, th.GradientEnd}
		for i, s := range slots {
			if s == nil {
				t.Errorf("theme %q: colour slot %d is unset", n, i)
			}
		}
	}
}

func TestSixBuiltins(t *testing.T) {
	want := []string{"catppuccin-mocha", "default", "dracula", "gruvbox-dark", "nord", "tokyo-night"}
	if !reflect.DeepEqual(Names(), want) {
		t.Fatalf("themes %v", Names())
	}
}

func TestGradientEnds(t *testing.T) {
	for _, n := range Names() {
		th, _ := Get(n)
		g := Gradient(th, 5)
		if len(g) != 5 || !strings.EqualFold(string(g[0]), hex(th.GradientStart)) || !strings.EqualFold(string(g[4]), hex(th.GradientEnd)) {
			t.Errorf("%s: gradient %v from %s to %s", n, g, hex(th.GradientStart), hex(th.GradientEnd))
		}
	}
	if g := Gradient(Theme{}, 0); g != nil {
		t.Fatal("n=0")
	}
}
