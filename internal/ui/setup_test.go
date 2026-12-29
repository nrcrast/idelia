package ui

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

func typeInto(s *setup, text string) {
	for _, r := range text {
		s.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

// A page has no folders, so it doesn't offer them, whatever is pressed.
func TestOnlyServers(t *testing.T) {
	for _, only := range []bool{false, true} {
		s := newSetup(theme.Theme{}, true, Options{OnlyServers: only, Static: true})
		if got := slices.Contains(s.fields(), fieldKind); got == only {
			t.Errorf("only servers %v: a choice of kind is %v", only, got)
		}
		for range 2 * len(s.fields()) {
			if seen := strings.Contains(ansi.Strip(s.view(100, 40)), "Folder"); seen == only {
				t.Errorf("only servers %v: Folder on the screen is %v", only, seen)
			}
			if s.isInput(s.focus) || s.focus == fieldKind {
				s.key(tea.KeyMsg{Type: tea.KeyRight})
			}
			if only && s.folder {
				t.Fatal("became a folder")
			}
			s.key(tea.KeyMsg{Type: tea.KeyTab})
		}
	}
	s := newSetup(theme.Theme{}, true, Options{OnlyServers: true, Static: true})
	typeInto(s, "nas")
	if got := s.inputs[fieldAddress].Value(); got != "nas" {
		t.Errorf("typing at once gives the address %q", got)
	}
}

// What to expect of an address shows once it is typed, and an address that
// can't work isn't tried.
func TestExpected(t *testing.T) {
	reach := func(address string) (string, bool) {
		return "about " + address, strings.HasPrefix(address, "http://bad")
	}
	for address, blocked := range map[string]bool{"http://bad": true, "http://good": false} {
		s := newSetup(theme.Theme{}, true, Options{OnlyServers: true, Reach: reach, Static: true})
		typeInto(s, address)
		screen := func() string { return ansi.Strip(s.view(100, 40)) }
		if strings.Contains(screen(), "about") {
			t.Errorf("%s: a note while still typing", address)
		}
		s.key(tea.KeyMsg{Type: tea.KeyTab})
		if !strings.Contains(screen(), "about "+address) {
			t.Errorf("%s: no note in\n%s", address, screen())
		}
		typeInto(s, "ann")
		s.key(tea.KeyMsg{Type: tea.KeyTab})
		typeInto(s, "secret")
		cmd := s.check()
		if (cmd == nil) != blocked || s.isErr != blocked {
			t.Errorf("%s: tried %v, error %v", address, cmd != nil, s.isErr)
		}
		s.stop()
	}
}
