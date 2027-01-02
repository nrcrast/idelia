package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A click finds the screen in each form of the top line.
func TestTabAt(t *testing.T) {
	a := &App{tab: tabPlaylists}
	for _, line := range []string{ansi.Strip(a.tabs(true)), ansi.Strip(a.closeTabs())} {
		for i, n := range tabNames {
			text := fmt.Sprintf("%d %s", i+1, n)
			from := strings.Index(line, text)
			for _, x := range []int{from, from + len(text) - 1} {
				if got, ok := tabAt(line, x); !ok || got != tab(i) {
					t.Errorf("%q, column %d: %d, %v", line, x, got, ok)
				}
			}
		}
	}
}
