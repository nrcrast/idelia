package theme

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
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

// The weights of text have to be told apart, also on the quiet cursor row.
func TestWeights(t *testing.T) {
	for _, dark := range []bool{true, false} {
		was := lipgloss.HasDarkBackground()
		lipgloss.SetHasDarkBackground(dark)
		for _, name := range Names() {
			th, _ := Get(name)
			c := map[string]colorful.Color{}
			for n, x := range map[string]lipgloss.TerminalColor{"fg": th.Fg, "soft": th.Soft, "muted": th.Muted, "quiet": th.QuietBg, "bright": th.SelectedBg} {
				v, err := colorful.Hex(hex(x))
				if err != nil {
					t.Fatalf("%s: %s: %v", name, n, err)
				}
				c[n] = v
			}
			for _, p := range []struct {
				a, b  string
				least float64
			}{{"fg", "soft", 0.05}, {"soft", "muted", 0.05}, {"fg", "quiet", 0.4}, {"quiet", "bright", 0.2}} {
				if d := c[p.a].DistanceLab(c[p.b]); d < p.least {
					t.Errorf("%s, dark %v: %s and %s are too alike: %.2f", name, dark, p.a, p.b, d)
				}
			}
		}
		lipgloss.SetHasDarkBackground(was)
	}
}
