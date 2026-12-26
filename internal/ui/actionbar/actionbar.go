// Package actionbar renders the bottom row of context-aware buttons.
package actionbar

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

// Action is a button in the action bar. Its Key is also a global shortcut.
type Action struct {
	Key   key.Binding
	Label string
	Run   func() tea.Cmd
}

// Text is the button's label, prefixed with its shortcut key.
func (a Action) Text() string {
	if k := a.Key.Help().Key; k != "" {
		return k + " " + a.Label
	}
	return a.Label
}

// Exec runs the action and returns its command (nil-safe).
func (a Action) Exec() tea.Cmd {
	if a.Run == nil {
		return nil
	}
	return a.Run()
}

// Model is the action bar state.
type Model struct {
	actions  []Action
	selected int
	Focused  bool
	width    int // width of the last View, for HitTest (0: unlimited)
}

const leftPad = 1

// gap is the space between buttons.
const gap = 2

// SetActions replaces the buttons, keeping the selection in range.
func (m *Model) SetActions(a []Action) {
	m.actions = a
	if m.selected >= len(a) {
		m.selected = len(a) - 1
	}
	if m.selected < 0 {
		m.selected = 0
	}
}

// Actions returns the current buttons.
func (m Model) Actions() []Action { return m.actions }

// SelectedIndex returns the index of the selected button.
func (m Model) SelectedIndex() int { return m.selected }

// Left selects the previous button.
func (m *Model) Left() {
	if m.selected > 0 {
		m.selected--
	}
}

// Right selects the next button.
func (m *Model) Right() {
	if m.selected < len(m.actions)-1 {
		m.selected++
	}
}

// Select selects button i if it exists.
func (m *Model) Select(i int) {
	if i >= 0 && i < len(m.actions) {
		m.selected = i
	}
}

// Activate runs the selected button.
func (m Model) Activate() tea.Cmd {
	if m.selected < 0 || m.selected >= len(m.actions) {
		return nil
	}
	return m.actions[m.selected].Exec()
}

// Click handles a click at column x: selects and runs the button there.
func (m *Model) Click(x int) tea.Cmd {
	i := m.HitTest(x)
	if i < 0 {
		return nil
	}
	m.selected = i
	return m.Activate()
}

// label is the button as shown: its key, then its label in lower case
// ("d download (8)").
func label(a Action) string {
	if k := a.Key.Help().Key; k != "" {
		return k + " " + strings.ToLower(a.Label)
	}
	return strings.ToLower(a.Label)
}

// short is the button with its key only, or its label when it has no key.
func short(a Action) string {
	if k := a.Key.Help().Key; k != "" {
		return k
	}
	return label(a)
}

// labels returns each button's text for the given width. When the full
// labels don't fit, buttons are shortened to their key from the right
// (the global help and quit buttons come last, so they go first).
func (m Model) labels(width int) []string {
	ls := make([]string, len(m.actions))
	total := leftPad
	for i, a := range m.actions {
		ls[i] = label(a)
		total += lipgloss.Width(ls[i]) + gap
	}
	for i := len(ls) - 1; i >= 0 && width > 0 && total-gap > width; i-- {
		sh := short(m.actions[i])
		total -= lipgloss.Width(ls[i]) - lipgloss.Width(sh)
		ls[i] = sh
	}
	return ls
}

// HitTest returns the index of the button at column x, or -1.
func (m Model) HitTest(x int) int {
	pos := leftPad
	for i, l := range m.labels(m.width) {
		w := lipgloss.Width(l)
		if m.width > 0 && pos+w > m.width {
			return -1 // cut off
		}
		if x >= pos && x < pos+w {
			return i
		}
		pos += w + gap
	}
	return -1
}

// View renders the bar on one row of the given width.
func (m *Model) View(th theme.Theme, width int) string {
	m.width = width
	keyStyle := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	selected := lipgloss.NewStyle().Foreground(th.SelectedFg).Background(th.SelectedBg)
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", leftPad))
	labels := m.labels(width)
	for i, a := range m.actions {
		if i > 0 {
			b.WriteString(strings.Repeat(" ", gap))
		}
		k := a.Key.Help().Key
		switch {
		case m.Focused && i == m.selected:
			b.WriteString(selected.Render(labels[i]))
		case k == "":
			b.WriteString(muted.Render(labels[i]))
		default:
			b.WriteString(keyStyle.Render(k))
			if rest := strings.TrimPrefix(labels[i], k); rest != "" {
				b.WriteString(muted.Render(rest))
			}
		}
	}
	// One row only: cut what still doesn't fit rather than wrap.
	line := b.String()
	if lipgloss.Width(line) > width {
		line = ansi.Truncate(line, width, "")
	}
	return lipgloss.NewStyle().Width(width).Render(line)
}
