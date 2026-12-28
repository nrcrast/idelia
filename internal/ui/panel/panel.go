// Package panel draws a rounded box with a title, and an optional counter,
// set into its top border:
//
//	╭─ Results · 112 files ──────╮
//	│ body                       │
//	╰────────────────────────────╯
//
// The focused panel's border and title use the theme's focus colours.
package panel

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

// Opts describes one panel.
type Opts struct {
	Title   string
	Counter string // shown after the title as "· Counter"; may be empty
	Focused bool
	// Thumb is the part of the right border, in rows of the body, that shows
	// the place in a long list; nothing if both are the same.
	Thumb [2]int
	// Footer is set into the bottom border, in FooterColor; may be empty.
	Footer      string
	FooterColor lipgloss.TerminalColor
	Width       int // the whole box, borders included
	Height      int
}

// Inner returns the body size of a w×h panel.
func Inner(w, h int) (int, int) { return max(w-2, 0), max(h-2, 0) }

// Origin returns where the body starts inside the panel, for mapping mouse
// coordinates.
func Origin() (x, y int) { return 1, 1 }

// Render returns body in a panel of exactly o.Width×o.Height cells. Body
// lines are padded or cut to the inner width, and rows past the inner
// height are dropped.
func Render(th theme.Theme, o Opts, body string) string {
	if o.Width < 2 || o.Height < 2 {
		return ""
	}
	iw, ih := Inner(o.Width, o.Height)
	bc := th.Border
	if o.Focused {
		bc = th.FocusBorder
	}
	border := lipgloss.NewStyle().Foreground(bc)
	title := lipgloss.NewStyle().Foreground(th.Muted)
	if o.Focused {
		title = lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	}
	counter := lipgloss.NewStyle().Foreground(th.Muted)

	// Top: ╭─ Title · Counter ─…─╮. Without room for both, the counter is
	// shortened, or dropped when too little of it would show, then the
	// title is shortened.
	var b strings.Builder
	room := iw - 4 // "─ " before the label, " ─" after
	t, c := o.Title, ""
	if o.Counter != "" {
		c = " · " + o.Counter
	}
	if ansi.StringWidth(t+c) > room {
		// Shorten the counter while it keeps a few cells, else drop it.
		if left := room - ansi.StringWidth(t); c != "" && left >= len(" · ")+4 {
			c = ansi.Truncate(c, left, "…")
		} else {
			c = ""
			t = ansi.Truncate(t, max(room, 0), "…")
		}
	}
	if t == "" || room <= 0 {
		b.WriteString(border.Render("╭" + strings.Repeat("─", iw) + "╮"))
	} else {
		rest := iw - 3 - ansi.StringWidth(t+c) // "─ " + label + " "
		b.WriteString(border.Render("╭─ ") + title.Render(t) + counter.Render(c) + border.Render(" "+strings.Repeat("─", rest)+"╮"))
	}

	lines := strings.Split(body, "\n")
	side := border.Render("│")
	for i := 0; i < ih; i++ {
		l := ""
		if i < len(lines) {
			l = ansi.Truncate(lines[i], iw, "")
		}
		right := side
		if i >= o.Thumb[0] && i < o.Thumb[1] {
			right = title.Render("┃")
		}
		b.WriteString("\n" + side + l + strings.Repeat(" ", max(iw-ansi.StringWidth(l), 0)) + right)
	}
	foot := ansi.Truncate(o.Footer, max(iw-4, 0), "…")
	if foot == "" {
		b.WriteString("\n" + border.Render("╰"+strings.Repeat("─", iw)+"╯"))
		return b.String()
	}
	rest := iw - 3 - ansi.StringWidth(foot)
	b.WriteString("\n" + border.Render("╰─ ") + lipgloss.NewStyle().Foreground(o.FooterColor).Render(foot) + border.Render(" "+strings.Repeat("─", rest)+"╯"))
	return b.String()
}
