package app_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func (s *screen) paste(text string) { s.prog.Send(tea.PasteMsg{Content: text}) }

func TestPaste(t *testing.T) {
	t.Parallel()
	srv := subsonictest.New(t, time.Minute, artists("Ann", "Bob")...)
	s := start(t, 120, 30, withServer(t, srv))
	s.sees("6 albums", "Ann song 0 7", "● Far")
	s.loses("loading")
	before := s.now()
	// Without a field, it isn't taken for keys: this would open the settings,
	// go to another screen, and quit.
	for _, x := range []string{"s", "3", "?", "q", "/bob"} {
		s.paste(x)
	}
	s.press("down", "up")
	time.Sleep(200 * time.Millisecond)
	if now := s.now(); now != before {
		t.Errorf("changed from\n%s\nto\n%s", before, now)
	}
	// In the filter it works as typing does.
	s.press("/")
	s.paste("bob")
	s.sees("3 of 6 albums")
	s.press("esc")
	s.sees("6 albums")
	s.press("5")
	s.paste("ann album 1")
	s.press("enter")
	s.sees("Ann album 1")
	s.loses("Bob album 1")
}

func TestPasteAtTheFirstStart(t *testing.T) {
	t.Parallel()
	s := startHome(t, 100, 30, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	s.sees("Where is your music?")
	s.paste("not a field")
	s.press("enter")
	s.paste("https://music.example.com")
	s.press("enter")
	s.paste("me")
	s.press("enter")
	s.paste("hidden words")
	s.sees("https://music.example.com", "************")
	if f := s.now(); strings.Contains(f, "hidden") || strings.Contains(f, "not a field") {
		t.Errorf("shows what it shouldn't:\n%s", f)
	}
}
