// Package overlay lays a small box of styled text over a larger one.
package overlay

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const reset = "\x1b[0m"

// Place returns base with box over it, whose upper left corner is at x, y. What
// doesn't fit into the lines of base is left out.
func Place(base, box string, x, y int) string {
	lines := strings.Split(base, "\n")
	for i, b := range strings.Split(box, "\n") {
		if y+i < 0 || y+i >= len(lines) {
			continue
		}
		l := lines[y+i]
		w := ansi.StringWidth(b)
		left := ansi.Truncate(l, x, "")
		right := ""
		if ansi.StringWidth(l) > x+w {
			right = ansi.TruncateLeft(l, x+w, "")
			// Half of a wide character can't be shown.
			for n := x + w + 1; ansi.StringWidth(right) > ansi.StringWidth(l)-x-w; n++ {
				right = ansi.TruncateLeft(l, n, "")
			}
			right = strings.Repeat(" ", ansi.StringWidth(l)-x-w-ansi.StringWidth(right)) + right
		}
		lines[y+i] = left + reset + strings.Repeat(" ", max(x-ansi.StringWidth(left), 0)) + b + reset + right
	}
	return strings.Join(lines, "\n")
}
