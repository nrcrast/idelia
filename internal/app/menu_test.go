package app_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

// menuKeys returns the keys that the open menu names.
func menuKeys(s *screen) []string {
	var out []string
	for _, l := range strings.Split(s.now(), "\n") {
		if strings.HasPrefix(l, "╰") {
			break // what plays is below
		}
		if r := []rune(l); len(r) > 22 && r[0] == '│' {
			if k := strings.TrimSpace(string(r[16:22])); k != "" {
				out = append(out, k)
			}
		}
	}
	return out
}

func TestMenu(t *testing.T) {
	t.Parallel()
	needMPV(t)
	both := subsonictest.Album{ID: "b", Title: "Both", Artist: "Bee", Tracks: []string{"Shared"}}
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One", "Two", "Three"}}, both)
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine", Tracks: []string{"a-1", "b-1"}},
		subsonictest.Playlist{ID: "smart", Name: "Smart", Tracks: []string{"a-2"}, ReadOnly: true})
	s := start(t, 118, 40, withServer(t, srv, folder(t, time.Minute, both)))
	s.sees("2 albums", "Three")

	// opens checks that the menu has the title and keys, and closes it.
	opens := func(title, want string) {
		t.Helper()
		s.press(".")
		s.sees("Actions · " + title)
		if got := strings.Join(menuKeys(s), " "); got != want {
			t.Errorf("%s has %s, want %s", title, got, want)
		}
		s.press("esc")
		s.loses("Actions · ")
	}
	const end = " L v f r s ?"
	opens("Album", "enter → a A P m S o M /"+end)
	s.press("down")
	s.sees("Shared")
	opens("Both", "enter → a A P m S c o M /"+end)
	s.press("up")
	s.sees("Three")
	s.press("right", "down")
	opens("Two", "enter a A P m S o M /"+end)
	s.press("3")
	opens("Ann", "enter S /"+end)
	s.press("4")
	s.sees("2 playlists")
	opens("Mine", "enter → a A S e D N /"+end)
	s.press("down")
	opens("Smart", "enter → a A S N /"+end)
	s.press("up", "right")
	s.sees("Shared")
	opens("One", "enter a A P m x K J S M /"+end)
	s.press("1")
	s.sees("Recently changed", "Both")
	opens("Both", "enter → a A P m S M /"+end)
	s.press(".")
	s.sees("shuffle this album", "shuffle everything")
	s.press("esc")

	// A key in the menu does what it does outside, and so does Enter.
	s.press("2")
	s.sees("Three")
	s.press(".", "a")
	s.sees("3 tracks added to Up next", "Press space to play the queue: 3 tracks")
	s.press("6")
	s.sees("3 tracks")
	opens("One", "enter x K J P m S X M"+end)
	s.press(".", "down", "enter") // remove
	s.sees("2 tracks, 2:00")
	s.press(".", "m")
	s.sees("1 track marked")
	s.press(".")
	s.sees("1 marked", "add them to a playlist")
	if ks := menuKeys(s); slices.Index(ks, "P") != 0 || slices.Contains(ks, "a") {
		t.Errorf("%v", ks)
	}
	s.press("U")
	s.loses("1 track marked")

	// What has no key: from the queue to the album.
	s.press("g", ".")
	s.sees("show its album, Album")
	for range 6 {
		s.press("down")
	}
	s.press("enter")
	s.sees("Ann · 1 album", "Three")

	// Music goes on being controlled.
	s.press("2", ".", "space")
	s.sees("Actions · ", "Playing · 1 of 2")
	s.press("esc")
	s.sees(". more")
}

func TestScan(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One"}})
	s := start(t, 118, 30, withServer(t, srv))
	s.sees("1 album")
	srv.Drop(subsonictest.Album{ID: "b", Title: "Brand New", Artist: "Bee", Tracks: []string{"Two"}})
	s.press("r") // reading again isn't enough
	s.press("f")
	s.sees("Far looks for new music", "Far (scanning)", "1 album")
	s.press("f") // not twice
	s.sees("Far has 1 new album", "2 albums", "Brand New")
	s.loses("scanning")
	if n := len(srv.Requests("startScan")); n != 1 {
		t.Errorf("%d scans", n)
	}
	s.press("f")
	s.sees("Far is up to date; no new albums")
	srv.ForbidScan()
	s.press("f")
	s.sees("the server doesn't allow that for your user", "2 albums")
}
