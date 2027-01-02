package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"github.com/nrcrast/idelia/internal/ui/theme"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// clock formats a length as 4:44 or 1:02:03.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// col fits s into exactly w cells: cut with "…" or padded.
func col(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) > w {
		s = runewidth.Truncate(s, w, "…")
	}
	return s + strings.Repeat(" ", max(w-runewidth.StringWidth(s), 0))
}

// tint colours a part of a row, unless the whole row has a colour of its own.
func tint(r treelist.Row, c color.Color, s string) string {
	if !r.Styled {
		return s
	}
	return lipgloss.NewStyle().Foreground(c).Render(s)
}

// rcol is col, right-aligned.
func rcol(s string, w int) string {
	return strings.Repeat(" ", max(w-runewidth.StringWidth(s), 0)) + strings.TrimRight(col(s, w), " ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// bar is a progress line of w cells.
func bar(th theme.Theme, done float64, w int) string {
	n := min(max(int(done*float64(w)+0.5), 0), w)
	return lipgloss.NewStyle().Foreground(th.Accent).Render(strings.Repeat("━", n)) +
		lipgloss.NewStyle().Foreground(th.Border).Render(strings.Repeat("─", w-n))
}

// wordmark is the name in the theme's gradient.
func wordmark(th theme.Theme) string {
	letters := []rune("♫ idelia")
	cols := theme.Gradient(th, len(letters))
	var b strings.Builder
	for i, r := range letters {
		b.WriteString(lipgloss.NewStyle().Foreground(cols[i]).Bold(true).Render(string(r)))
	}
	return b.String()
}

// horn is the logo, docs/assets/logo.svg, in characters.
var horn = []string{
	" ▄▄    █▄   ",
	"████   ███▄ ",
	" ▀▀  ▄█████▄",
	"  ▄█████████",
	" ███▀▀  ▀▀▀▀",
	" ███        ",
}

// logo is the horn in the theme's colour.
func logo(th theme.Theme) string {
	return lipgloss.NewStyle().Foreground(th.GradientStart).Render(strings.Join(horn, "\n"))
}

// fit cuts s to w by h cells.
func fit(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	lines = lines[:min(len(lines), h)]
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, w, "")
	}
	return strings.Join(lines, "\n")
}
