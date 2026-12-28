// Package theme defines idelia's colour themes. All UI colours come from
// the active Theme; components never hard-code colours.
package theme

import (
	"sort"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// DefaultName is the theme used when none (or an unknown one) is configured.
const DefaultName = "default"

// Theme is a named set of colour slots.
type Theme struct {
	Name string

	Fg     lipgloss.TerminalColor // normal text
	Soft   lipgloss.TerminalColor // between Fg and Muted; made from them if nil
	Muted  lipgloss.TerminalColor // secondary text, hints
	Accent lipgloss.TerminalColor // app name, highlights

	Border      lipgloss.TerminalColor // unfocused borders
	FocusBorder lipgloss.TerminalColor // border of the active focus area

	SelectedFg lipgloss.TerminalColor // cursor row / selected button text
	SelectedBg lipgloss.TerminalColor // cursor row / selected button background
	QuietBg    lipgloss.TerminalColor // cursor row of a list without the focus; Border if nil
	Marked     lipgloss.TerminalColor // marked rows

	Success lipgloss.TerminalColor
	Warning lipgloss.TerminalColor
	Error   lipgloss.TerminalColor

	TabActiveFg   lipgloss.TerminalColor
	TabActiveBg   lipgloss.TerminalColor
	TabInactiveFg lipgloss.TerminalColor

	// GradientStart and GradientEnd are blended for the wordmark and
	// progress bars. They must be hex colours (lipgloss.Color or
	// AdaptiveColor of "#rrggbb").
	GradientStart lipgloss.TerminalColor
	GradientEnd   lipgloss.TerminalColor
}

// hex returns c's hex value for the terminal's background (the dark one
// of an AdaptiveColor when the background is dark).
func hex(c lipgloss.TerminalColor) string {
	switch c := c.(type) {
	case lipgloss.Color:
		return string(c)
	case lipgloss.AdaptiveColor:
		if lipgloss.HasDarkBackground() {
			return c.Dark
		}
		return c.Light
	}
	return ""
}

// Gradient returns n colours blended from th.GradientStart to
// th.GradientEnd in the Lab colour space. With n == 1 it returns the start.
func Gradient(th Theme, n int) []lipgloss.Color {
	if n <= 0 {
		return nil
	}
	a, errA := colorful.Hex(hex(th.GradientStart))
	b, errB := colorful.Hex(hex(th.GradientEnd))
	out := make([]lipgloss.Color, n)
	for i := range out {
		if errA != nil || errB != nil {
			out[i] = lipgloss.Color(hex(th.Accent))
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

var registry = map[string]Theme{}

func register(t Theme) {
	if t.Soft == nil {
		t.Soft = between(t.Fg, t.Muted)
	}
	if t.QuietBg == nil {
		t.QuietBg = t.Border
	}
	registry[t.Name] = t
}

// between mixes two colours of the same kind.
func between(x, y lipgloss.TerminalColor) lipgloss.TerminalColor {
	mix := func(x, y string) string {
		a, errA := colorful.Hex(x)
		b, errB := colorful.Hex(y)
		if errA != nil || errB != nil {
			return x
		}
		return a.BlendLab(b, 0.45).Clamped().Hex()
	}
	switch x := x.(type) {
	case lipgloss.Color:
		if y, ok := y.(lipgloss.Color); ok {
			return lipgloss.Color(mix(string(x), string(y)))
		}
	case lipgloss.AdaptiveColor:
		if y, ok := y.(lipgloss.AdaptiveColor); ok {
			return lipgloss.AdaptiveColor{Light: mix(x.Light, y.Light), Dark: mix(x.Dark, y.Dark)}
		}
	}
	return x
}

// Get returns the theme with the given name, or the default theme if there
// is none. The second result reports whether the name was found.
func Get(name string) (Theme, bool) {
	if t, ok := registry[name]; ok {
		return t, true
	}
	return registry[DefaultName], false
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
