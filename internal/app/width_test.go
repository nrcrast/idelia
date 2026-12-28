package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

func wideServer(t *testing.T) *subsonictest.Server {
	var names []string
	for i := range 30 {
		names = append(names, fmt.Sprintf("Artist %02d", i))
	}
	as := artists(names...)
	for i := range as {
		as[i].Year, as[i].Cover = 1970+i%40, coverPNG(t)
	}
	srv := subsonictest.New(t, time.Minute, as...)
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine"})
	return srv
}

// Every screen is exactly as large as the window, with and without music, and
// with a menu over it.
func TestAllScreensFitAllSizes(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := wideServer(t)
	for _, plays := range []bool{false, true} {
		o := withServer(t, srv)
		o.Covers = "coarse"
		s := start(t, 120, 30, o)
		s.sees("Artist 00 album 0")
		if plays {
			s.press("enter")
			s.sees("Playing")
		}
		for _, k := range []string{"1", "2", "3", "4", "5", "6", "7", "s", "?"} {
			s.press("esc", "esc", k)
			for _, menu := range []bool{false, true} {
				if menu {
					if strings.Contains("5s?", k) {
						continue
					}
					s.press(".")
				}
				for _, w := range []int{60, 79, 80, 99, 100, 159, 160, 240} {
					for _, h := range []int{16, 23, 24, 40, 70} {
						s.size(w, h)
						s.until(fmt.Sprintf("screen %s (menu %v) isn't %d by %d", k, menu, w, h), func(f string) bool {
							return lipgloss.Height(f) == h && lipgloss.Width(f) == w
						})
					}
				}
				s.press("esc")
			}
		}
		s.size(120, 30)
	}
}

func TestCursorStaysWhenTheSizeChanges(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o := withServer(t, wideServer(t))
	o.Covers = "coarse"
	s := start(t, 90, 24, o)
	s.sees("Artist 00 album 0")
	s.loses("song 0 0") // one list
	s.press("enter")
	s.sees("Playing")
	for range 40 {
		s.press("down")
	}
	for _, w := range []int{170, 90, 60, 240, 100} {
		s.size(w, 24)
		s.press(".")
		s.sees("Actions · Artist 13 album 2")
		s.press("esc")
		s.loses("Actions · ")
	}
	s.press("3", "down", "down")
	for _, w := range []int{170, 90, 60, 240, 100} {
		s.size(w, 24)
		s.press(".")
		s.sees("Actions · Artist 02")
		s.press("esc")
		s.loses("Actions · ")
	}
}

func TestArtistsBesideTheirAlbums(t *testing.T) {
	t.Parallel()
	s := start(t, 100, 24, withServer(t, wideServer(t)))
	s.press("3")
	s.sees("Artists · 30 artists", "Artist 00 · 3 albums", "Artist 00 album 2")
	s.press("down")
	s.sees("Artist 01 · 3 albums", "Artist 01 album 0")
	s.loses("Artist 00 album 2")
	s.press("/", "2", "9")
	s.sees("Artist 29 album 1")
	s.press("x")
	s.sees("No artist matches")
	s.loses("Artist 29")
	s.press("esc", "esc")
	s.size(99, 24)
	s.sees("Artist 00", "Artist 01")
	s.loses("Artist 00 album")
}

func TestColumnWithWhatPlays(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o := withServer(t, wideServer(t))
	o.Covers = "coarse"
	s := start(t, 180, 45, o)
	s.sees("Artist 00 album 0", "Nothing playing", "Press Enter")
	s.press("enter")
	s.sees("Playing · 1 of 8", "▀", "track 1 of 8", " Next ", "song 0 1", "0:01")
	// Messages have a place, too, and the time stays.
	s.press("down", "a")
	s.sees("8 tracks added to Up next", "Playing · 1 of 16", "8:00", "1:00")
	s.press("n")
	s.sees("Playing · 2 of 16")
	for _, k := range []string{"1", "3", "4", "5"} {
		s.press(k)
		s.sees("Playing · 2 of 16", "▀", " Next ")
		if k == "5" {
			s.press("esc")
		}
	}
	s.press("6")
	s.sees("Queue · 16 tracks", "▀")
	s.loses(" Next ")
	s.press("X", "2")
	s.sees("Nothing playing", "Press Enter")
	s.loses("▀")
}
