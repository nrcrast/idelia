package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// clickOn clicks on a text on the screen, some columns from its start.
func (s *screen) clickOn(text string, more int) {
	s.t.Helper()
	s.sees(text)
	for y, l := range strings.Split(s.now(), "\n") {
		if before, _, ok := strings.Cut(l, text); ok {
			s.prog.Send(tea.MouseClickMsg{X: ansi.StringWidth(before) + more, Y: y, Button: tea.MouseLeft})
			return
		}
	}
	s.t.Fatalf("no %q to click on", text)
}

func TestLyrics(t *testing.T) {
	t.Parallel()
	needMPV(t)
	sec := time.Second
	long := []subsonictest.Line{{Text: "Plain first"}}
	for i := range 60 {
		long = append(long, subsonictest.Line{Text: fmt.Sprint("Plain line ", i)})
	}
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "a", Title: "Timed", Artist: "Ann", Tracks: []string{"One", "Two", "Three"},
			Lyrics: []subsonictest.Line{{At: 0, Text: "Begin"}, {At: 1500 * time.Millisecond, Text: "Soon"}, {At: 30 * sec, Text: "Half " + strings.Repeat("and so on ", 20)}, {At: 50 * sec, Text: "End"}}},
		subsonictest.Album{ID: "b", Title: "Untimed", Artist: "Bee", Tracks: []string{"Four"}, Untimed: true, Lyrics: long})
	s := start(t, 120, 24, withServer(t, srv))
	s.sees("2 albums", "Two")
	s.press("enter")
	s.sees("Playing · 1 of 3")
	s.press("6")
	s.sees("tab lyrics", "Queue · ")
	s.press("tab")
	s.sees("Lyrics · One", "▸ Begin", "tab queue")
	s.loses("Queue · ")
	// It goes on with the music, at the right time.
	s.sees("▸ Soon")
	if at := regexp.MustCompile(`0:0[1-3]`).FindString(s.now()); at == "" {
		t.Errorf("not at the right time:\n%s", s.now())
	}
	// Also after a jump, by a click in the middle of the bar.
	for y, l := range strings.Split(s.now(), "\n") {
		if strings.Contains(l, "─ 1:00") && strings.Contains(l, " 0:0") {
			s.prog.Send(tea.MouseClickMsg{X: 61, Y: y, Button: tea.MouseLeft})
		}
	}
	s.sees("▸ Half and so on", "0:3")
	// Keys for the queue do nothing here.
	s.press("x", "X", "J", ".", "enter")
	s.sees("Playing · 1 of 3", "Lyrics · One")
	s.loses("Actions")
	// The next one has none: it says so, and the one after shows the queue.
	s.press("n")
	s.sees("There are no lyrics for this track", "Playing · 2 of 3")
	s.press("n")
	s.sees("Playing · 3 of 3", "Queue · 3 tracks")

	s.press("2", "down", "enter", "6", "tab")
	s.sees("Plain first", "scroll")
	s.press("G")
	s.sees("Plain line 59")
	s.press("g")
	s.sees("Plain first")
	s.press("pgdown")
	s.loses("Plain first")
	s.size(80, 24)
	s.sees("Lyrics · Four", "Plain line")
	s.press("esc")
	s.sees("Queue · 1 track")
}

func TestLocalLyrics(t *testing.T) {
	t.Parallel()
	needMPV(t)
	dir := folder(t, time.Minute, subsonictest.Album{Title: "Here", Artist: "Ann", Tracks: []string{"One"}})
	if err := os.WriteFile(filepath.Join(dir, "Here", "1.lrc"), []byte("[00:00.00]From a file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := start(t, 100, 24, withServer(t, subsonictest.New(t, time.Minute), dir))
	s.sees("1 album", "One")
	s.press("enter", "6")
	s.sees("Playing · 1 of 1")
	s.press("tab")
	s.sees("▸ From a file")
}

func TestThemesInTheSettings(t *testing.T) {
	t.Parallel()
	o := withServer(t, subsonictest.New(t, time.Minute, artists("Ann")...))
	s := start(t, 100, 40, o)
	s.sees("Ann album 0")
	s.press("s", "down", "down", "down", "down", "down", "down", "down")
	s.sees("Press Enter to choose a theme")
	s.press("enter")
	s.sees("─ Colours ─", "now")
	theme := func() string {
		return regexp.MustCompile(`Colours +(.*?)  `).FindStringSubmatch(s.now())[1]
	}
	s.press("esc")
	s.loses("─ Colours ─")
	was := theme()
	s.press("enter", "down")
	s.press("esc")
	s.loses("─ Colours ─")
	if theme() != was {
		t.Errorf("%s stays after esc", theme())
	}
	s.press("enter", "g", "down", "enter")
	s.loses("─ Colours ─")
	now := theme()
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.Theme == now })
}

func TestClicks(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, artists("Ann", "Bob")...)
	for _, size := range [][2]int{{60, 20}, {80, 24}, {120, 30}, {180, 40}} {
		s := start(t, size[0], size[1], withServer(t, srv))
		s.sees("Ann album 0")
		s.clickOn(" 3 ", 1)
		s.sees("Artists · 2 artists")
		s.clickOn(" 2 ", 1)
		s.sees("Albums · 6 albums")
		s.clickOn("enter play", 7)
		s.sees("Playing")
		s.clickOn("space pause", 0)
		s.sees("Paused")
		s.clickOn("space play", 9)
		s.sees("Playing")
		for _, k := range []string{"2", "6"} { // the bar is elsewhere on each
			s.press(k)
			s.sees("─ 1:00")
			s.press("[", "[", "[", "[", "[", "[", "[") // to the start, also from the end
			s.sees("0:0")
			s.clickOn("─ 1:00", -3)
			s.sees("0:5")
		}
		s.clickOn("  ? ", 2)
		s.sees("Keys")
		s.clickOn(" 1 ", 1)
		s.sees("─ Home ")
		s.clickOn("─ Home ", 2) // nothing
		s.sees("─ Home ")
	}
}

// Lyrics can be asked for before the tracks of the album that was started are
// there. They are for its track then, not for the one that still plays.
func TestLyricsOfWhatIsAboutToPlay(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "a", Title: "Without", Artist: "Ann", Tracks: []string{"One"}},
		subsonictest.Album{ID: "b", Title: "With", Artist: "Bee", Tracks: []string{"Two"}, Untimed: true, Lyrics: []subsonictest.Line{{Text: "Words of two"}}})
	s := start(t, 120, 24, withServer(t, srv))
	s.sees("2 albums", "One")
	s.press("enter")
	s.sees("Playing · 1 of 1")
	release := srv.Hold("b")
	s.press("down", "enter", "6", "tab")
	s.sees("There are no lyrics for this track") // of the old one
	release()
	s.sees("Words of two")
}
