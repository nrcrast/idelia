// Package theme defines idelia's colour themes. All UI colours come from
// the active Theme; components never hard-code colours.
package theme

import (
	"image/color"
	"sort"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/lucasb-eyer/go-colorful"
)

// DefaultName is the theme used when none (or an unknown one) is configured.
const DefaultName = "default"

// Theme is a named set of colour slots.
type Theme struct {
	Name string

	Fg     color.Color // normal text
	Soft   color.Color // between Fg and Muted; made from them if nil
	Muted  color.Color // secondary text, hints
	Accent color.Color // app name, highlights

	Border      color.Color // unfocused borders
	FocusBorder color.Color // border of the active focus area

	SelectedFg color.Color // cursor row / selected button text
	SelectedBg color.Color // cursor row / selected button background
	QuietBg    color.Color // cursor row of a list without the focus; Border if nil
	Marked     color.Color // marked rows

	Success color.Color
	Warning color.Color
	Error   color.Color

	TabActiveFg   color.Color
	TabActiveBg   color.Color
	TabInactiveFg color.Color

	// GradientStart and GradientEnd are blended for the wordmark and
	// progress bars. They must be hex colours.
	GradientStart color.Color
	GradientEnd   color.Color

	Few bool // the terminal has 16 colours, too few for a quiet cursor row
}

// Terminal is what the colours depend on.
type Terminal struct {
	Dark    bool // the background
	Colours colorprofile.Profile
}

// hex returns c as "#rrggbb", or nothing for none.
func hex(c color.Color) string {
	if c == nil {
		return ""
	}
	x, _ := colorful.MakeColor(c)
	return x.Hex()
}

// Gradient returns n colours blended from th.GradientStart to
// th.GradientEnd in the Lab colour space. With n == 1 it returns the start.
func Gradient(th Theme, n int) []color.Color {
	if n <= 0 {
		return nil
	}
	a, errA := colorful.Hex(hex(th.GradientStart))
	b, errB := colorful.Hex(hex(th.GradientEnd))
	out := make([]color.Color, n)
	for i := range out {
		if errA != nil || errB != nil {
			out[i] = th.Accent
			continue
		}
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		out[i] = lipgloss.Color(a.BlendLab(b, t).Clamped().Hex())
	}
	return out
}

// registry has what makes each theme, for a dark or a light terminal. pick
// returns the colour that fits.
var registry = map[string]func(pick func(light, dark string) color.Color) Theme{}

// between mixes two colours.
func between(x, y color.Color) color.Color {
	a, okA := colorful.MakeColor(x)
	b, okB := colorful.MakeColor(y)
	if !okA || !okB {
		return x
	}
	return lipgloss.Color(a.BlendLab(b, 0.45).Clamped().Hex())
}

// Get returns the theme with the given name, or the default theme if there
// is none, in the colours for a terminal. The second result reports whether
// the name was found.
func Get(name string, on Terminal) (Theme, bool) {
	build, ok := registry[name]
	if !ok {
		name, build = DefaultName, registry[DefaultName]
	}
	t := build(func(light, dark string) color.Color {
		if on.Dark {
			return lipgloss.Color(dark)
		}
		return lipgloss.Color(light)
	})
	t.Name, t.Few = name, on.Colours == colorprofile.ANSI
	if t.Soft == nil {
		t.Soft = between(t.Fg, t.Muted)
	}
	if t.QuietBg == nil {
		t.QuietBg = t.Border
	}
	return t, ok
}

// Names returns the names of all built-in themes, sorted.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
