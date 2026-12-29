package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var (
	// aBar is the progress bar with its times.
	aBar  = regexp.MustCompile(`\d+:\d\d(?::\d\d)? ([━─]+) \d+:\d\d`)
	aTab  = regexp.MustCompile(` (\d)( [A-Z][a-z]+)? `)
	named = map[string]tea.KeyMsg{"enter": {Type: tea.KeyEnter}, "esc": {Type: tea.KeyEsc}, "tab": {Type: tea.KeyTab}, "space": {Type: tea.KeySpace, Runes: []rune{' '}}}
)

// click deals with what isn't in a list: the names of the screens, the keys in
// the bottom row, and the progress bar. It goes by what is on the screen, so
// that it fits every layout.
func (a *App) click(x, y int) (done bool, cmd tea.Cmd) {
	switch {
	case y == 0:
		if to, ok := tabAt(ansi.Strip(a.header()), x); ok {
			return true, a.changeTab(to)
		}
		return true, nil
	case y == a.h-1:
		if a.typing {
			return true, nil
		}
		bar := a.bottomBar()
		bar.View(a.theme, a.w)
		if i := bar.HitTest(x); i >= 0 {
			k := a.bottomKeys()[i][0]
			msg, ok := named[k]
			if !ok {
				msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
			}
			return true, a.key(msg)
		}
		return true, nil
	}
	if s := a.player.State(); s.Playing && s.Length > 0 {
		if lines := strings.Split(a.View(), "\n"); y < len(lines) {
			if part, ok := barAt(ansi.Strip(lines[y]), x); ok {
				a.player.SeekTo(time.Duration(part * float64(s.Length)))
				return true, nil
			}
		}
	}
	return false, nil
}

// tabAt returns the screen that is named at a column of the header.
func tabAt(line string, x int) (tab, bool) {
	for at := 0; ; {
		m := aTab.FindStringSubmatchIndex(line[at:])
		if m == nil {
			return 0, false
		}
		from, to := at+m[0], at+m[1]
		n := int(line[at+m[2]] - '1')
		if n >= 0 && n < len(tabNames) && (m[4] < 0 || strings.HasPrefix(line[at+m[2]:], fmt.Sprintf("%d %s ", n+1, tabNames[n]))) &&
			x >= ansi.StringWidth(line[:from]) && x < ansi.StringWidth(line[:to]) {
			return tab(n), true
		}
		at = to
	}
}

// barAt returns which part of the progress bar in a line is before a column.
func barAt(line string, x int) (float64, bool) {
	m := aBar.FindStringSubmatchIndex(line)
	if m == nil {
		return 0, false
	}
	from, w := ansi.StringWidth(line[:m[2]]), ansi.StringWidth(line[m[2]:m[3]])
	if x < from || x >= from+w {
		return 0, false
	}
	return (float64(x-from) + 0.5) / float64(w), true
}
