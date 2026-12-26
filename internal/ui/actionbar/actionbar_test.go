package actionbar

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

type ranMsg string

func act(k, label string) Action {
	return Action{
		Key:   key.NewBinding(key.WithKeys(k), key.WithHelp(k, label)),
		Label: label,
		Run:   func() tea.Cmd { return func() tea.Msg { return ranMsg(label) } },
	}
}

func TestNavigationAndActivate(t *testing.T) {
	var m Model
	m.SetActions([]Action{act("a", "Alpha"), act("b", "Beta"), act("q", "Quit")})
	m.Left()
	if m.SelectedIndex() != 0 {
		t.Fatal("left at start should stay")
	}
	m.Right()
	m.Right()
	m.Right()
	if m.SelectedIndex() != 2 {
		t.Fatalf("selected = %d", m.SelectedIndex())
	}
	if got := m.Activate()(); got != ranMsg("Quit") {
		t.Fatalf("activate ran %v", got)
	}
}

func TestClickRunsButton(t *testing.T) {
	var m Model
	m.SetActions([]Action{act("a", "Alpha"), act("b", "Beta")})
	// " a alpha  b beta": Beta starts at col 1+7+2 = 10
	if got := m.HitTest(0); got != -1 {
		t.Errorf("HitTest(0) = %d", got)
	}
	if got := m.HitTest(1); got != 0 {
		t.Errorf("HitTest(1) = %d", got)
	}
	if got := m.HitTest(9); got != -1 {
		t.Errorf("HitTest(gap) = %d", got)
	}
	cmd := m.Click(12)
	if cmd == nil || cmd() != ranMsg("Beta") || m.SelectedIndex() != 1 {
		t.Fatalf("click did not run Beta")
	}
}

func TestSetActionsClamps(t *testing.T) {
	var m Model
	m.SetActions([]Action{act("a", "A"), act("b", "B"), act("c", "C")})
	m.Select(2)
	m.SetActions([]Action{act("a", "A")})
	if m.SelectedIndex() != 0 {
		t.Fatalf("selected = %d", m.SelectedIndex())
	}
	m.SetActions(nil)
	if m.Activate() != nil {
		t.Fatal("activate on empty bar should be nil")
	}
}

func TestNarrowBarShortensFromRightAndNeverWraps(t *testing.T) {
	th, _ := theme.Get("default")
	var m Model
	m.SetActions([]Action{act("/", "Search"), act("R", "Re-run"), act("?", "Help"), act("q", "Quit")})
	// full: " / search  R re-run  ? help  q quit" = 35 columns
	v := ansi.Strip(m.View(th, 35))
	if v != " / search  R re-run  ? help  q quit" {
		t.Fatalf("full width: %q", v)
	}
	v = ansi.Strip(m.View(th, 28))
	if strings.TrimRight(v, " ") != " / search  R re-run  ?  q" {
		t.Fatalf("narrow: %q", v)
	}
	// hit testing follows the shortened layout: "q" is at 24
	if got := m.HitTest(24); got != 3 {
		t.Fatalf("HitTest(24) = %d", got)
	}
	v = m.View(th, 8)
	if strings.Contains(v, "\n") || lipgloss.Width(v) != 8 {
		t.Fatalf("too narrow should cut, not wrap: %q", v)
	}
	// " /  R  ?" fits in 8; "q" (column 10) is cut off
	if got := m.HitTest(4); got != 1 {
		t.Fatalf("HitTest(4) = %d", got)
	}
	if got := m.HitTest(10); got != -1 {
		t.Fatalf("cut-off button hit: %d", got)
	}
}
