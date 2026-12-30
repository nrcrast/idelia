package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.senan.xyz/taglib"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// folder makes a music folder of WAV files, which are lossless.
func folder(t *testing.T, length time.Duration, albums ...subsonictest.Album) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "Records")
	for _, a := range albums {
		for i, title := range a.Tracks {
			path := filepath.Join(dir, a.Title, string(rune('1'+i))+".wav")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, subsonictest.Silence(length), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := taglib.WriteTags(path, map[string][]string{taglib.Title: {title}, taglib.Artist: {a.Artist}, taglib.AlbumArtist: {a.Artist},
				taglib.Album: {a.Title}, taglib.TrackNumber: {string(rune('1' + i))}}, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

func saved(t *testing.T, path string, ok func(config.Config) bool) {
	t.Helper()
	var c config.Config
	for range 500 {
		c, _ = config.Load(path)
		if ok(c) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("saved %+v", c)
}

func TestFolderOnly(t *testing.T) {
	t.Parallel()
	needMPV(t)
	dir := folder(t, time.Minute, subsonictest.Album{Title: "Homemade", Artist: "Me", Tracks: []string{"Uno", "Dos"}})
	s := start(t, 100, 24, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	s.sees("Where is your music?")
	s.press("right", "enter", dir+"/nowhere", "enter")
	s.sees("doesn't exist")
	for range "/nowhere" {
		s.press("backspace")
	}
	s.press("enter")
	s.sees("─ Home ", "added today") // a folder has dates, but no plays
	s.press("2")
	s.sees("Homemade", "● Records", "Uno")
	s.press("enter")
	s.sees("Playing", "1 of 2 · Records WAV", "▸    1  Uno")
}

func TestMixed(t *testing.T) {
	t.Parallel()
	needMPV(t)
	both := subsonictest.Album{ID: "b", Title: "In Both", Artist: "Middle", Tracks: []string{"Shared"}, Suffix: "flac"}
	leftover := both
	leftover.ID, leftover.Empty = "old", true
	srv := subsonictest.New(t, time.Minute, leftover, both,
		subsonictest.Album{ID: "s", Title: "Only There", Artist: "Aaa", Tracks: []string{"Far"}})
	dir := folder(t, time.Minute, both, subsonictest.Album{Title: "Only Here", Artist: "Zzz", Tracks: []string{"Near"}})
	path, cache := filepath.Join(t.TempDir(), "c.yaml"), t.TempDir()
	o := app.Options{ConfigPath: path, CacheDir: cache}
	s := start(t, 130, 39, o)
	signIn(s, srv.URL)
	s.sees("Only There", "3 albums")

	// Add the folder; the mixed view shows every album once.
	s.press("s")
	s.sees("Lossless first", "3 albums", "Add a library")
	s.press("a")
	s.sees("Add a library.", "Nothing playing")
	s.press("right", "enter", dir, "enter")
	s.sees("● All", "○ Navidrome", "○ Records", "3 albums", "Navidrome + Records")

	// Equal quality: the local copy plays. c changes to the others.
	s.press("/", "both", "enter", "enter")
	s.sees("1 of 1 · Records WAV", "In Both · Records WAV")
	s.press("c")
	s.sees("This album has no tracks") // the leftover
	s.press("c")
	s.sees("In Both · Navidrome FLAC")
	s.press("enter")
	s.sees("1 of 1 · Navidrome FLAC")
	s.press("c")
	s.sees("In Both · Records WAV")

	// The view changes and the music goes on.
	s.press("esc", "v")
	s.sees("● Navidrome", "○ All", "1 of 1 · Navidrome FLAC")
	s.loses("Only Here")
	s.press("v")
	s.sees("● Records", "2 albums", "Only Here")
	s.loses("Only There")
	saved(t, path, func(c config.Config) bool { return c.View == "Records" })

	// The next start remembers it. The preference changes what plays.
	s = start(t, 130, 30, o)
	s.sees("● Records", "2 albums")
	s.press("v")
	s.sees("● All", "3 albums")
	s.press("s", "right", "right")
	s.sees("Server first")
	saved(t, path, func(c config.Config) bool { return c.PreferCopy == "server" })
	s.press("esc", "/", "both", "enter", "enter")
	s.sees("1 of 1 · Navidrome FLAC")

	// Without the server, the local copy plays.
	srv.SetDown(true)
	s.press("esc", "r")
	s.sees("✕ Navidrome", "2 albums")
	s.press("/", "both", "enter", "enter")
	s.sees("1 of 1 · Records WAV")

	// Remove the server. It takes two presses, and the folder stays.
	s.press("s", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "x")
	s.sees("Press x again")
	s.press("x")
	s.loses("Navidrome")
	saved(t, path, func(c config.Config) bool { return len(c.Libraries) == 1 && c.Libraries[0].Name == "Records" })
	s.press("x", "x")
	s.sees("Where is your music?")
	if _, err := os.Stat(filepath.Join(dir, "In Both", "1.wav")); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(cache + "/*"); len(left) > 0 {
		t.Errorf("left in the cache: %v", left)
	}
}

func TestSettingsFitSmallScreens(t *testing.T) {
	t.Parallel()
	srv := server(t, time.Second)
	s := start(t, 50, 14, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	signIn(s, srv.URL)
	s.sees("First Light")
	s.press("s", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
	s.sees("+ Add a library")
	s.press("enter")
	s.until("no setup", func(f string) bool { return !strings.Contains(f, "+ Add") })
	s.press("esc", "esc")
	s.sees("First Light")
}
