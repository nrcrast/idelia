package app_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// withServer returns options for the server as the library Far, and folders.
func withServer(t *testing.T, srv *subsonictest.Server, folders ...string) app.Options {
	t.Helper()
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	c := config.Config{Libraries: []config.Library{{Name: "Far", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token}}}
	for i, dir := range folders {
		c.Libraries = append(c.Libraries, config.Library{Name: fmt.Sprint("Disk", i), Type: config.TypeFolder, Path: dir})
	}
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "queue.json")}
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	return o
}

// has waits until a playlist on the server is as wanted: its name and tracks.
func has(t *testing.T, srv *subsonictest.Server, id string, want ...string) {
	t.Helper()
	for range 500 {
		if slices.Equal(srv.Playlist(id), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("the server has %q, want %q", srv.Playlist(id), want)
}

func TestPlaylists(t *testing.T) {
	t.Parallel()
	needMPV(t)
	both := subsonictest.Album{ID: "b", Title: "Both", Artist: "Bee", Tracks: []string{"Shared"}}
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One", "Two", "Three"}}, both)
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine", Tracks: []string{"a-1", "a-2", "gone", "a-3"}},
		subsonictest.Playlist{ID: "smart", Name: "Smart", Tracks: []string{"a-2", "a-1"}, ReadOnly: true})
	s := startHome(t, 118, 30, withServer(t, srv, folder(t, time.Minute, both, subsonictest.Album{Title: "Near", Artist: "Me", Tracks: []string{"Here"}})))
	s.press("4")
	s.sees("2 playlists", "Mine", "4 tracks", "Smart", "read-only")

	// A change says first what gets lost with it.
	s.press("right")
	s.sees("Three", "1 hidden without a file")
	s.press("J")
	s.sees("Press J again")
	time.Sleep(1200 * time.Millisecond)
	has(t, srv, "p", "Mine", "a-1", "a-2", "gone", "a-3")
	s.press("J")
	has(t, srv, "p", "Mine", "a-2", "a-1", "a-3")
	s.loses("saving…")
	s.press("x")
	has(t, srv, "p", "Mine", "a-2", "a-3")
	s.press("u")
	has(t, srv, "p", "Mine", "a-2", "a-1", "a-3")
	s.loses("saving…")
	s.press("enter")
	s.sees("Playing · 2 of 3")

	// Someone else's change isn't overwritten.
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine", Tracks: []string{"a-3", "a-3"}},
		subsonictest.Playlist{ID: "smart", Name: "Smart", Tracks: []string{"a-2", "a-1"}, ReadOnly: true})
	s.press("x")
	s.sees("wasn't saved: it was changed somewhere else", "2 tracks, 2:00")
	has(t, srv, "p", "Mine", "a-3", "a-3")

	// Read-only ones only play.
	s.press("esc", "down")
	s.sees("2 playlists")
	s.press("D")
	s.sees("Smart can't be changed")
	s.press("enter")
	s.sees("Playing · 1 of 2")

	// New, rename, delete.
	s.press("N")
	s.sees("Name of the new playlist on Far")
	s.press("q", "1", "enter")
	s.sees("3 playlists", "q1")
	has(t, srv, "new2", "q1")
	s.press("down", "e")
	s.sees("New name for q1")
	s.press("x", "enter")
	has(t, srv, "new2", "q1x")
	s.sees("q1 is called q1x now")
	s.press("up", "up", "D")
	s.sees("Press D again to delete Mine")
	s.press("down", "D") // another one: asks again
	s.sees("Smart can't be changed")
	if srv.Playlist("p") == nil {
		t.Fatal("deleted without asking")
	}
	s.press("up", "D", "D")
	s.sees("Mine is deleted", "2 playlists")
	has(t, srv, "p")

	// Adding: the server's copy of what plays from the folder.
	s.press("2")
	s.sees("Both")
	s.press("/", "b", "o", "t", "h", "enter", "P")
	s.sees("Add Both to", "New playlist", "q1x")
	s.press("down", "enter")
	has(t, srv, "new2", "q1x", "b-1")
	s.press("esc", "/", "n", "e", "a", "r", "enter", "P")
	s.sees("This music is only in a folder")
	s.press("esc", "/", "a", "l", "b", "u", "m", "enter")
	s.sees("1 of 3 albums", " 2  Two")
	s.press("right", "down", "P", "enter")
	s.sees("Name of the new playlist")
	s.press("z", "enter")
	s.sees("z is on Far now")
	has(t, srv, "new2", "q1x", "b-1")
}

// A change is saved even if idelia is quit at once.
func TestQuitSavesPlaylist(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One", "Two"}})
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine", Tracks: []string{"a-1", "a-2"}})
	s := startHome(t, 118, 30, withServer(t, srv))
	s.press("4")
	s.sees("1 playlist")
	s.press("right")
	s.sees("Two")
	s.press("x", "q")
	has(t, srv, "p", "Mine", "a-2")
}

// Going through a long playlist takes no longer than through a short one. How
// long that is depends on the machine, and on what else it does.
func TestLongPlaylist(t *testing.T) {
	t.Parallel()
	needMPV(t)
	al := subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann"}
	p := subsonictest.Playlist{ID: "p", Name: "Long", ReadOnly: true}
	for i := range 10000 {
		al.Tracks = append(al.Tracks, fmt.Sprint("Track ", i))
		p.Tracks = append(p.Tracks, fmt.Sprintf("a-%d", i+1))
	}
	srv := subsonictest.New(t, time.Minute, al)
	srv.SetPlaylists(p, subsonictest.Playlist{ID: "s", Name: "Short", ReadOnly: true, Tracks: p.Tracks[:100]})
	s := startHome(t, 118, 30, withServer(t, srv))
	s.press("4")
	s.sees("10000 tracks")
	began := time.Now()
	s.press("right")
	s.sees("Track 5")
	t.Log("opened after", time.Since(began))
	down := func() time.Duration {
		s.press("g")
		s.sees("Track 0 ")
		began := time.Now()
		for range 50 {
			s.press("down")
		}
		s.sees("Track 50 ")
		return time.Since(began)
	}
	// The quickest of a few, in turn, as the machine may be busy in between.
	long, short := time.Hour, time.Hour
	for range 3 {
		long = min(long, down())
		s.press("left", "down", "right")
		s.sees("Short · 100 tracks")
		short = min(short, down())
		s.press("left", "up", "right")
		s.sees("Long · 10000 tracks")
	}
	t.Logf("50 rows down: %v, in a short playlist %v", long, short)
	if long > 3*short+100*time.Millisecond {
		t.Errorf("50 rows down took %v, in a short playlist %v", long, short)
	}
	s.press("S")
	s.sees("Playing · 1 of 10000")
	s.press("6")
	s.sees("Queue · 10000 tracks")
	if f := s.now(); strings.Contains(f, "Track 1 ") && strings.Contains(f, "Track 2 ") {
		t.Error("not shuffled")
	}
}

// Albums and tracks are marked across lists and added together.
func TestMarks(t *testing.T) {
	t.Parallel()
	needMPV(t)
	both := subsonictest.Album{ID: "b", Title: "Both", Artist: "Bee", Tracks: []string{"Shared"}}
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann", Tracks: []string{"One", "Two", "Three"}}, both,
		subsonictest.Album{ID: "c", Title: "Last", Artist: "Cat", Tracks: []string{"Four", "Five"}})
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine"})
	s := start(t, 140, 30, withServer(t, srv, folder(t, time.Minute, both, subsonictest.Album{Title: "Near", Artist: "Dan", Tracks: []string{"Here"}})))
	s.sees("4 albums", "Three")

	// Two tracks of the first album, then two albums, one of them a folder's.
	s.press("right", "down", "m", "m")
	s.sees("2 tracks marked", "*    2  Two", "P 2 marked to playlist")
	s.press("left", "down", "m")
	s.sees("1 album and 2 tracks marked", "*Bee")
	s.press("G", "m")
	s.sees("2 albums and 2 tracks marked")
	s.press("P")
	s.sees("Add 1 album and 2 tracks to", "Mine")
	s.press("down", "enter")
	has(t, srv, "p", "Mine", "a-2", "a-3", "b-1")
	s.sees("1 only in a folder is left out", "1 album marked")
	s.press("U")
	s.loses("1 album marked")

	// A whole album, without one track.
	s.press("g", "m")
	s.sees("1 album marked")
	s.press("up")
	s.sees("Three")
	s.press("right", "g")
	s.sees("*    1  One")
	s.press("m")
	s.sees("2 tracks marked")
	s.press("M")
	s.sees("3 tracks marked")
	s.press("M")
	s.loses(" marked")

	// They stay while searching, and a failure loses none.
	s.press("M", "5")
	s.press("f", "i", "v", "e")
	s.sees("1 result")
	s.press("tab", "m")
	s.sees("4 tracks marked")
	s.press("a")
	s.sees("4 tracks added to Up next")
	s.loses(" marked")
	s.press("m")
	s.sees("1 track marked")
	s.press("P", "enter")
	s.sees("Name of the new playlist")
	srv.SetDown(true)
	s.press("z", "enter")
	s.sees("That didn't work", "1 track marked")
	srv.SetDown(false)
	s.press("P", "enter", "z", "enter")
	s.sees("z is on Far now, with Five")
	has(t, srv, "new1", "z", "c-2")
	s.loses(" marked")

	// What is there already is only added when asked for twice.
	toZ := func() {
		t.Helper()
		s.press("P")
		s.sees("New playlist", "│ z ")
		s.press("down", "down", "enter")
	}
	toZ()
	s.sees("That track is already in z")
	has(t, srv, "new1", "z", "c-2")
	toZ()
	s.sees("Added Five to z again")
	has(t, srv, "new1", "z", "c-2", "c-2")
	toZ()
	s.sees("That track is already in z")
	s.press("2", "G", "up")
	s.sees("Four", "Five")
	toZ()
	s.sees("Added 1 track to z; 1 was already in it")
	has(t, srv, "new1", "z", "c-2", "c-2", "c-1")
}
