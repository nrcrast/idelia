package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

func TestNarrowHomeNamesItsParts(t *testing.T) {
	t.Parallel()
	o, _ := withHistory(t)
	s := startHome(t, 80, 24, o)
	s.sees("│ Rediscover  ", "│ Stations  ", "│ Recently changed  ")
	s.press("m")
	s.sees("* 1", "2 Albums", "7 Suggestions") // marks don't push the screens away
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
		s.sees("✕ Far", "Home · without Far, which can't be read", "7 Suggestions")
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
	s.sees("added to Up next", "space play", "enter play", ". all actions")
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
		for _, want := range []string{"1 to 7", "scan for new files", "before the rest", "quit"} {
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

func TestHomeShowsMore(t *testing.T) {
	t.Parallel()
	var names []string
	for i := range 30 {
		names = append(names, fmt.Sprintf("Artist %02d", i))
	}
	as := artists(names...)
	for i := range as {
		as[i].Created = time.Now().Add(-time.Duration(i) * time.Hour)
	}
	s := startHome(t, 100, 30, withServer(t, subsonictest.New(t, time.Minute, as...)))
	s.sees("Recently changed", " more ")
	if f := s.now(); strings.Contains(f, "Artist 06 album 1") || !strings.Contains(f, "+ New station") {
		t.Error(f)
	}
	s.press("G", "enter")
	s.loses(" more ")
	s.press("G")
	s.sees("Artist 06 album 1")
	s.press("2", "1") // short again next time
	s.sees(" more ")
}

// What a window is about stays visible, wherever the cursor is.
func TestWindowsLeaveTheRowVisible(t *testing.T) {
	t.Parallel()
	var names []string
	for i := range 40 {
		names = append(names, fmt.Sprintf("Artist %02d", i))
	}
	for _, size := range [][2]int{{60, 16}, {80, 24}, {120, 35}} {
		srv := subsonictest.New(t, time.Minute, artists(names...)...)
		srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine"})
		s := start(t, size[0], size[1], withServer(t, srv))
		s.sees("Artist 00 album")
		for _, move := range []string{"g", "down", "pgdown", "down", "G", "up"} {
			s.press(move)
			time.Sleep(20 * time.Millisecond)
			for _, k := range []string{".", "P"} {
				s.press(k)
				s.sees(map[string]string{".": "Actions · ", "P": "New playlist"}[k])
				_, name, _ := strings.Cut(s.now(), map[string]string{".": "Actions · ", "P": "Add "}[k])
				if name = strings.TrimSpace(name)[:9]; size[1] >= 24 && !strings.Contains(s.now(), "│ "+name) {
					t.Errorf("%v: %s after %s hides %s:\n%s", size, k, move, name, s.now())
				}
				s.press("esc")
				s.loses("╭─ A" + map[string]string{".": "ctions", "P": "dd"}[k])
			}
		}
	}
}
