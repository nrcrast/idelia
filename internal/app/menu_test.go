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
	from := -1 // the column where the menu starts
	for _, l := range strings.Split(s.now(), "\n") {
		r := []rune(l)
		switch before, _, ok := strings.Cut(l, "╭─ Actions"); {
		case ok:
			from = len([]rune(before))
		case from < 0:
		case len(r) <= from+22 || r[from] != '│':
			return out
		default:
			if k := strings.TrimSpace(string(r[from+16 : from+22])); k != "" {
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
	opens("Album", "enter → a A P m S R o M /"+end)
	s.press("down")
	s.sees("Shared")
	opens("Both", "enter → a A P m S R c o M /"+end)
	s.press("up")
	s.sees("Three")
	s.press("right", "down")
	opens("Two", "enter a A P m S R o M /"+end)
	s.press("3")
	opens("Ann", "enter S R /"+end)
	s.press("4")
	s.sees("2 playlists")
	opens("Mine", "enter → a A S e D N /"+end)
	s.press("down")
	opens("Smart", "enter → a A S N /"+end)
	s.press("up", "right")
	s.sees("Shared")
	opens("One", "enter a A P m x K J R S M /"+end)
	s.press("1")
	s.sees("+ New station", "Recently changed", "Both")
	s.press("down")
	opens("Both", "enter → a A P m R S N M /"+end)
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
	opens("One", "enter x K J P m R S X M T"+end)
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
	s.sees(". all actions")
}

func TestScan(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One"}})
	s := start(t, 118, 30, withServer(t, srv))
	s.sees("1 album")
	for range 500 { // the last scan is asked for at the start, not a minute later
		if len(srv.Requests("getScanStatus")) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := len(srv.Requests("getScanStatus")); n != 1 {
		t.Errorf("asked %d times", n)
	}
	srv.Drop(subsonictest.Album{ID: "b", Title: "Brand New", Artist: "Bee", Tracks: []string{"Two"}})
	s.press("r") // reading again isn't enough
	s.press("f")
	s.sees("Scanning Far for new files", "Far (scanning)", "1 album")
	s.press("f") // not twice
	s.sees("Far has 1 new album", "2 albums", "Brand New")
	s.loses("scanning")
	if n := len(srv.Requests("startScan")); n != 1 {
		t.Errorf("%d scans", n)
	}
	s.press("f")
	s.sees("Far is up to date. There are no new albums")
	srv.ForbidScan()
	s.press("f")
	s.sees("the server doesn't allow that for your user", "2 albums")
}

// What a server finds by itself shows without a key, and moves nothing.
func TestShowsNewMusic(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var as []subsonictest.Album
	for _, id := range []string{"b", "c", "d"} {
		as = append(as, subsonictest.Album{ID: id, Title: "Album " + id, Artist: "Artist " + id, Tracks: []string{id + " one", id + " two", id + " three"}})
	}
	srv := subsonictest.New(t, time.Minute, as...)
	o := withServer(t, srv)
	o.CheckEvery = 200 * time.Millisecond
	s := start(t, 118, 30, o)
	s.sees("3 albums", "b two")
	s.press("down")
	s.sees("c two")
	s.press("right", "down", "m")
	s.sees("1 track marked")
	time.Sleep(500 * time.Millisecond) // it knows the last scan now
	lists := len(srv.Requests("getAlbumList2"))
	time.Sleep(500 * time.Millisecond)
	if n := len(srv.Requests("getAlbumList2")); n != lists {
		t.Errorf("the albums were read %d times more without a scan", n-lists)
	}

	srv.Drop(subsonictest.Album{ID: "a", Title: "Album a", Artist: "Artist a", Tracks: []string{"a one"}},
		subsonictest.Album{ID: "c", Title: "Album c", Artist: "Artist c", Tracks: []string{"c one", "c two", "c three", "c four"}})
	srv.Scan()
	s.sees("4 albums", "New in Far: Album a by Artist a", "c four", "1 track marked")
	s.press("enter") // still on the third track of the same album
	s.sees("Playing · 3 of 4", "c three")

	// A server that was away comes back by itself.
	srv.SetDown(true)
	s.press("r")
	s.sees("✕")
	srv.SetDown(false)
	s.sees("4 albums")
	s.loses("✕")
}
