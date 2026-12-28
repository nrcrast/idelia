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
	s.press("o")
	s.sees("recently changed")
	for range 4 {
		s.press("o")
	}
	s.sees("recently added")
	s.until("not by date", first("Later")) // the server says nothing about its albums
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.Order == "added" })

	// One artist from both libraries.
	s.press("3")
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
	s.press("2")
	s.sees("3 albums, recently added")
}

func TestSearch(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, srv := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("5")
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
	s.sees("Bjork · 2 albums", "3 tracks, 3:00")
	// A failing library doesn't hold back the other.
	srv.SetDown(true)
	s.press("5", "/", "x", "backspace", "enter")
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
	s.press("6")
	s.sees("The queue is empty")
	s.press("2", "/", "early", "enter", "a")
	s.sees("3 tracks added to Up next", "Press space to play the queue: 3 tracks")
	s.press("/", "backspace", "backspace", "backspace", "backspace", "backspace", "later", "enter")
	s.sees("Rain Again")
	s.press("right", "down", "a", "6")
	s.sees("4 tracks, 4:00, 4 up next", "│ Up next ", "▹ Rain Song", "Two")

	order := func(want string) {
		t.Helper()
		s.until("order isn't "+want, func(f string) bool {
			var got []string
			for _, l := range strings.Split(f, "\n")[2:12] {
				_, l, _ = strings.Cut(l, "││") // the queue is on the right
				if fs := strings.Fields(strings.Trim(l, "▸▹│┃ ")); len(fs) > 2 {
					got = append(got, fs[0])
				}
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
	s.sees("Playing · 2 of 4", "Home MP3", "track 1 of 3", "▸ Rain Song", "│ Up next ")
	s.press("g", "enter")
	s.sees("Playing · 1 of 4", "Disk WAV")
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
	s.sees("Keys", "add to Up next")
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
	s.sees("Nothing playing", "Press space to") // "go on" if a second had played
	s.press("6")
	s.sees("▹ Other")
	s.press("space")
	s.sees("Playing · 2 of 3", "Home MP3 · volume 90%")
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
		for _, k := range []string{"3", "5", "esc", "6", "2", "?", "esc", "s", "a", "esc", "esc"} {
			s.press(k)
			s.until(fmt.Sprintf("wrong size after %q", k), func(f string) bool { return lipgloss.Height(f) == size[1] && lipgloss.Width(f) == size[0] })
		}
	}
}

func TestUpNextAndAlbums(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, _ := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("/", "later", "enter", "a")
	s.sees("2 tracks added to Up next")
	s.press("/")
	for range "later" {
		s.press("backspace")
	}
	s.press("early", "enter", "enter")
	s.sees("Playing · 1 of 5 · Home MP3")
	s.press("6")
	s.sees("│ Up next ", " Rain Again", "│ Then ", " Other", "5 tracks, 5:00, 2 up next")
	s.press("n")
	s.sees("2 of 5", "Disk WAV", "track 1 of 2", "│ Up next ")
}

func TestLeavingTheSearchField(t *testing.T) {
	t.Parallel()
	o, _ := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("3", "5")
	s.sees("Type to search", "tab to the results")
	s.press("5") // text, not a screen
	s.sees("Search: 5")
	s.press("backspace", "esc") // nothing found: back to where it was opened
	s.sees("Artists · 2 artists")
	s.press("5", "rain")
	s.sees("2 results")
	s.press("tab")
	s.loses("tab to the results")
	s.press("tab")
	s.sees("tab to the results")
	s.press("esc", "2")
	s.sees("3 albums")
	s.press("5", "esc")
	s.sees("3 albums")
}

func TestKeysBehindTheHelp(t *testing.T) {
	t.Parallel()
	o, _ := twoLibraries(t, time.Minute)
	s := start(t, 130, 40, o)
	s.sees("3 albums")
	s.press("s", "down", "down", "down", "down", "down", "down")
	s.sees("Add a library")
	s.press("?")
	s.sees("Keys")
	s.press("x", "x", "esc")
	s.sees("Add a library", "Home", "Disk")
	if f := s.now(); strings.Contains(f, "Press x again") {
		t.Errorf("a key went behind the help:\n%s", f)
	}
}

func TestLateAlbumDoesNotReplaceNewerMusic(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, srv := twoLibraries(t, time.Minute)
	release := srv.Hold("s1")
	defer release()
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	s.press("/", "early", "enter", "enter", "a") // it doesn't come
	s.sees("Loading tracks")
	s.press("/")
	for range "early" {
		s.press("backspace")
	}
	s.press("later", "enter", "enter")
	s.sees("Playing · 1 of 2 · Disk WAV")
	release()
	s.sees("3 tracks added to Up next", "1 of 5 · Disk WAV")
}

func TestServerGoneInTheMiddle(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, srv := twoLibraries(t, time.Minute)
	s := start(t, 130, 30, o)
	s.sees("3 albums")
	srv.Cut()
	s.press("/", "early", "enter", "enter")
	s.sees("Playing · 1 of 3")
	s.sees(`Stopped at "Rain Song": Home can't be reached`, "go on with Rain Song at 0:0")
	srv.SetDown(false)
	s.press("space")
	s.sees("Playing · 1 of 3", "0:04")
}

func TestNamesOnlyWhereTheyTellSomething(t *testing.T) {
	t.Parallel()
	var as []subsonictest.Album
	for i := range 9 {
		as = append(as, subsonictest.Album{ID: fmt.Sprint(i), Title: fmt.Sprint("Title ", i), Artist: "Someone", Tracks: []string{"x"}})
	}
	srv := subsonictest.New(t, time.Second, as...)
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")}
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Faraway", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token},
		{Name: "Nearby", Type: config.TypeFolder, Path: folder(t, time.Second, subsonictest.Album{Title: "Mine", Artist: "Zed", Tracks: []string{"y"}})}}}); err != nil {
		t.Fatal(err)
	}
	s := start(t, 118, 30, o)
	s.sees("10 albums", "x ")
	var with []string
	for _, l := range strings.Split(s.now(), "\n")[2:14] {
		left := string([]rune(l)[:64])
		if strings.Contains(left, "Nearby") || strings.Contains(left, "Faraway") {
			with = append(with, left)
		}
	}
	if len(with) != 1 || !strings.Contains(with[0], "Mine") {
		t.Errorf("libraries are named in %q", with)
	}
}

func TestSearchForInitials(t *testing.T) {
	t.Parallel()
	as := []subsonictest.Album{{ID: "r", Title: "Murmur", Artist: "R.E.M.", Tracks: []string{"x"}}}
	for i := range 30 { // all have an r, an e and an m
		as = append(as, subsonictest.Album{ID: fmt.Sprint(i), Title: fmt.Sprint("Other ", i), Artist: fmt.Sprint("Drummer ", i), Tracks: []string{"x"}},
			subsonictest.Album{ID: fmt.Sprint("s", i), Title: fmt.Sprint("More ", i), Artist: fmt.Sprint("A Supreme ", i), Tracks: []string{"x"}})
	}
	srv := subsonictest.New(t, time.Second, as...)
	s := start(t, 118, 30, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	signIn(s, srv.URL)
	s.sees("61 albums")
	s.press("5")
	for _, q := range []string{"R.E.M.", "rem"} {
		s.press(q)
		s.until("R.E.M. isn't first for "+q, func(f string) bool {
			ls := strings.Split(f, "\n")
			return strings.Contains(ls[2], q) && strings.Contains(ls[3], "Artists") && strings.HasPrefix(ls[4], "│ R.E.M. ") && !strings.Contains(f, "Drummer")
		})
		for range q {
			s.press("backspace")
		}
	}
}
