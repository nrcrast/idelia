package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// twoLibraries starts with a server and a folder set up.
func twoLibraries(t *testing.T, length time.Duration) (app.Options, *subsonictest.Server) {
	t.Helper()
	srv := subsonictest.New(t, length,
		subsonictest.Album{ID: "s1", Title: "Early", Artist: "Björk", Year: 1990, Tracks: []string{"Rain Song", "Other", "Last"}},
		subsonictest.Album{ID: "s2", Title: "Alone", Artist: "Zed", Year: 2020, Tracks: []string{"Zee"}})
	dir := folder(t, length, subsonictest.Album{Title: "Later", Artist: "Bjork", Tracks: []string{"Rain Again", "Two"}})
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "state", "queue.json")}
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Home", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token},
		{Name: "Disk", Type: config.TypeFolder, Path: dir}}}); err != nil {
		t.Fatal(err)
	}
	return o, srv
}

func TestArtistsAndOrder(t *testing.T) {
	t.Parallel()
	o, _ := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums, by artist")
	first := func(title string) func(string) bool {
		return func(f string) bool { return strings.Contains(strings.Split(f, "\n")[2], title) }
	}
	s.press("o")
	s.until("not by title", first("Alone"))
	s.press("o")
	s.sees("newest first")
	s.press("o")
	s.sees("recently added")
	s.until("not by date", first("Later")) // the server says nothing about its albums
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.Order == "added" })

	// One artist from both libraries.
	s.press("2")
	s.sees("Artists · 2 artists", "2 albums", "Disk + Home")
	s.press("enter")
	s.sees("Bjork · 2 albums", "Early", "Later")
	s.loses("Alone")
	s.press("right")
	s.press("esc", "esc")
	s.sees("Artists · 2 artists")
	s.press("/", "ze")
	s.sees("1 of 2 artists")
	s.press("enter", "enter")
	s.sees("Zed · 1 album", "Alone")
	s.press("1")
	s.sees("3 albums, recently added")
}

func TestSearch(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, srv := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("3")
	s.sees("Type to search")
	s.press("rain")
	s.sees("2 results", "Rain Song", "Rain Again", "Home", "Disk")
	// A track, and the rest of its album.
	s.press("enter", "enter")
	s.sees("Playing · 1 of 3 · Home MP3", "Rain Song  Björk · Early")
	// Artists and albums; right opens an album.
	s.press("/")
	for range "rain" {
		s.press("backspace")
	}
	s.press("bjork")
	s.sees("Artist", "Album", "Later")
	s.press("enter", "down", "down", "right")
	s.sees("Bjork · 2 albums", "Tracks · ")
	// A failing library doesn't hold back the other.
	srv.SetDown(true)
	s.press("3", "/", "x", "backspace", "enter")
	s.until("no search", func(f string) bool { return strings.Contains(f, "no tracks from Home") })
	s.sees("Rain Again")
	// The view applies to the search.
	srv.SetDown(false)
	s.press("v")
	s.sees("● Home", "Rain Song")
	s.loses("Rain Again")
}

func TestQueue(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, _ := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("4")
	s.sees("The queue is empty")
	s.press("1", "/", "early", "enter", "a")
	s.sees("3 tracks added", "Press space to play the queue: 3 tracks")
	s.press("/", "backspace", "backspace", "backspace", "backspace", "backspace", "later", "enter")
	s.sees("Rain Again")
	s.press("right", "down", "a", "4")
	s.sees("4 tracks, 4:00", "▹ Rain Song", "Two")

	order := func(want string) {
		t.Helper()
		s.until("order isn't "+want, func(f string) bool {
			var got []string
			for _, l := range strings.Split(f, "\n")[2:6] {
				got = append(got, strings.Fields(strings.TrimLeft(l, "│ ▸▹"))[0])
			}
			return strings.Join(got, " ") == want
		})
	}
	order("Rain Other Last Two")
	s.press("G", "K", "K")
	order("Rain Two Other Last")
	s.press("g", "J")
	order("Two Rain Other Last")
	s.press("space") // it was at Rain Song
	s.sees("Playing · 2 of 4 · Home MP3", "▸ Rain Song")
	s.press("g", "enter")
	s.sees("Playing · 1 of 4 · Disk WAV")
	s.press("-", "-")
	s.sees("volume 90%")
	s.press("]")
	s.sees("0:1")
	s.press("G", "x")
	s.sees("3 tracks, 3:00")

	// Controls work from the other screens, and the list stays.
	s.press("s")
	s.sees("Settings")
	s.press("space")
	s.sees("Paused", "Settings")
	s.press("?")
	s.sees("Keys", "add to the end of the queue")
	s.press("n")
	s.sees("2 of 3", "Keys")
	s.press("esc", "esc")

	// It is kept while running, not only at the end, and has no secrets.
	var b []byte
	for range 500 {
		if b, _ = os.ReadFile(o.QueuePath); strings.Contains(string(b), `"index":1`) && strings.Contains(string(b), `"volume":90`) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(string(b), `"index":1`) || strings.Contains(string(b), "rest/") {
		t.Errorf("kept %s", b)
	}
	s = start(t, 130, 30, o)
	s.sees("Nothing playing", "Press space to play the queue: 3 tracks")
	s.press("4")
	s.sees("▹ Rain Song")
	s.press("space")
	s.sees("Playing · 2 of 3 · Home MP3 · volume 90%")
	s.press("X")
	s.sees("The queue is empty", "Nothing playing")
}

func TestPlaysAreReported(t *testing.T) {
	t.Parallel()
	needMPV(t)
	both := subsonictest.Album{ID: "b", Title: "Both", Artist: "B", Tracks: []string{"One", "Two"}}
	srv := subsonictest.New(t, 2*time.Second, both,
		subsonictest.Album{ID: "s", Title: "Server", Artist: "S", Tracks: []string{"Skipped", "Heard"}})
	dir := folder(t, 2*time.Second, both, subsonictest.Album{Title: "Mine", Artist: "Z", Tracks: []string{"Private"}})
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")}
	if err := config.Save(o.ConfigPath, config.Config{PreferCopy: "local", View: "Disk", Libraries: []config.Library{
		{Name: "Home", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token},
		{Name: "Disk", Type: config.TypeFolder, Path: dir}}}); err != nil {
		t.Fatal(err)
	}
	reports := func(want string) {
		t.Helper()
		var got []string
		for range 800 {
			got = nil
			for _, r := range srv.Requests("scrobble") {
				got = append(got, r.URL.Query().Get("id")+" "+r.URL.Query().Get("submission"))
			}
			if strings.Join(got, ", ") == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("reported %q, want %q", got, want)
	}
	s := start(t, 130, 30, o)
	// Only here: nothing is reported. In both: the local files play, and
	// count for the server's copy, also when only the folder is shown.
	s.sees("● Disk", "2 albums", "Mine")
	s.until("server not loaded", func(string) bool { return len(srv.Requests("getAlbumList2")) > 0 })
	s.press("G", "enter")
	s.sees("Private", "1 of 1 · Disk WAV", "Nothing playing")
	reports("")
	s.press("g", "enter")
	s.sees("2 of 2 · Disk WAV")
	reports("b-1 false, b-1 true, b-2 false, b-2 true")
	// From the server, skipped at once.
	s.press("v", "v")
	s.sees("● Home")
	s.press("G", "enter")
	s.sees("Skipped  S")
	reports("b-1 false, b-1 true, b-2 false, b-2 true, s-1 false")
	s.press("n")
	reports("b-1 false, b-1 true, b-2 false, b-2 true, s-1 false, s-2 false, s-2 true")
}

func TestAllScreensFit(t *testing.T) {
	t.Parallel()
	o, _ := twoLibraries(t, time.Minute)
	for _, size := range [][2]int{{40, 12}, {80, 24}, {110, 24}, {200, 60}} {
		s := start(t, size[0], size[1], o)
		s.sees("Early")
		for _, k := range []string{"2", "3", "esc", "4", "1", "?", "esc", "s", "a", "esc", "esc"} {
			s.press(k)
			s.until(fmt.Sprintf("wrong size after %q", k), func(f string) bool { return lipgloss.Height(f) == size[1] && lipgloss.Width(f) == size[0] })
		}
	}
}
