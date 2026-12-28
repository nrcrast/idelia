package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

func TestNarrowHomeNamesItsParts(t *testing.T) {
	t.Parallel()
	o, _ := withHistory(t)
	s := startHome(t, 80, 24, o)
	s.sees("Rediscover Aaa", "Stations", "Changed")
	s.press("m")
	s.sees("* 1", "2 Albums", "7 New") // marks don't push the screens away
}

func TestServerGoneStaysVisible(t *testing.T) {
	t.Parallel()
	for _, w := range []int{80, 120} {
		srv := subsonictest.New(t, time.Minute, artists("Alpha")...)
		o := withServer(t, srv, folder(t, time.Second, subsonictest.Album{Title: "Demos", Artist: "Beta", Tracks: []string{"One"}}))
		s := startHome(t, w, 24, o)
		s.sees("Alpha album", "Demos")
		srv.SetDown(true)
		s.press("r")
		s.sees("✕ Far", "Home · without Far, which can't be read", "7 New")
		s.press("2")
		s.sees("without Far")
		srv.SetDown(false)
		s.press("r")
		s.sees("Alpha album")
		s.loses("without Far")
	}
}

func TestNoticesLeaveTheKeysVisible(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, artists("Alpha")...)
	s := start(t, 120, 30, withServer(t, srv))
	s.sees("Alpha album")
	s.press("a")
	s.sees("added to Up next", "space play", "R radio")
	s.press(".")
	s.sees("added to Up next", "esc back")
}

func TestHelpFits(t *testing.T) {
	t.Parallel()
	srv := subsonictest.New(t, time.Minute, artists("Alpha")...)
	for _, w := range []int{60, 80, 120, 200} {
		s := startHome(t, w, 24, withServer(t, srv))
		s.sees("Alpha")
		s.press("?")
		s.sees("Keys")
		var all strings.Builder
		for range 60 {
			all.WriteString(s.now())
			s.press("down")
			time.Sleep(3 * time.Millisecond)
		}
		// The ends of long texts (which can be on two rows), and nothing in the
		// first column.
		for _, want := range []string{"1 to 7", "scan its files", "before the rest", "quit"} {
			if !strings.Contains(strings.Join(strings.Fields(all.String()), " "), want) && (w == 80 || w == 200) {
				t.Errorf("%d: no %q", w, want)
			}
		}
		for _, l := range strings.Split(all.String(), "\n") {
			if r := []rune(l); len(r) > 3 && r[0] == '│' && r[1] != ' ' {
				t.Errorf("%d: %s", w, l)
			}
		}
	}
}
