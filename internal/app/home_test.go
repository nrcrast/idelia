package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/demo"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// withHistory starts with a server on which some albums have been played.
func withHistory(t *testing.T) (app.Options, *subsonictest.Server) {
	t.Helper()
	ago := func(days int) time.Time { return time.Now().AddDate(0, 0, -days) }
	four := []string{"One", "Two", "Three", "Four"}
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "loved", Title: "Loved", Artist: "Aaa", Tracks: four, Created: ago(500), Plays: 40, Played: ago(200)},
		subsonictest.Album{ID: "unheard", Title: "Unheard", Artist: "Bbb", Tracks: four, Created: ago(400)},
		subsonictest.Album{ID: "daily", Title: "Daily", Artist: "Ccc", Tracks: four, Created: ago(300), Changed: ago(0), Plays: 90, Played: ago(1)},
		subsonictest.Album{ID: "fresh", Title: "Fresh", Artist: "Ddd", Tracks: four, Created: ago(1)},
		subsonictest.Album{ID: "more", Title: "More", Artist: "Aaa", Tracks: []string{"Five"}, Created: ago(600)})
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "queue.json")}
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Home server", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token}}}); err != nil {
		t.Fatal(err)
	}
	return o, srv
}

func kept(t *testing.T, path, want string) {
	t.Helper()
	var b []byte
	for range 500 {
		if b, _ = os.ReadFile(path); strings.Contains(string(b), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("never kept %s: %s", want, b)
}

func TestHome(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, srv := withHistory(t)
	s := startHome(t, 118, 30, o)
	s.sees("Rediscover", "last played in", "never played", "Recently changed", "added yesterday")
	rows := slices.DeleteFunc(strings.Split(s.now(), "\n")[2:], func(l string) bool {
		return strings.Trim(l, "│ ") == "" || strings.Contains("Rediscover Stations Recently changed", strings.Trim(l, "│ "))
	})
	for i, want := range []string{"Loved", "Unheard", "+ New station", "Daily", "Fresh"} {
		if !strings.Contains(rows[i], want) {
			t.Errorf("row %d isn't %s:\n%s", i, want, s.now())
		}
	}
	if !strings.Contains(rows[3], "changed yesterday") { // after Fresh was added
		t.Errorf("row %q", rows[3])
	}

	// Enter plays, and the next start goes on there.
	s.press("enter")
	s.sees("Playing · 1 of 4", "One  Aaa")
	s.press("n")
	s.sees("Two  Aaa")
	s.runs(1) // while it loads, seeking does nothing
	s.press("]", "]")
	s.sees("0:2")
	s.press("space")
	s.sees("Paused")
	kept(t, o.QueuePath, `"position":2`) // even if idelia never gets to quit
	s.quit()

	// The music goes on before the server has listed the albums.
	release := srv.HoldLists()
	defer release()
	s = startHome(t, 118, 30, o)
	s.sees("Continue", "Two, at 0:2", "Press space to go on with Two at 0:2")
	s.press("g", "enter")
	s.sees("Playing · 2 of 4", "0:2")
	s.loses("Continue")
	release()
	s.sees("Rediscover")

	// Right opens the album, / searches everything, and Esc comes back.
	s.press("g", "right")
	s.sees("Aaa · 2 albums", "4 tracks, 4:00")
	s.press("1", "/", "fresh")
	s.sees("Search: fresh", "Ddd")
	s.press("esc", "esc")
	s.sees("─ Home ")
}

func TestHomeDoesNotWaitForASilentServer(t *testing.T) {
	t.Parallel()
	o, srv := twoLibraries(t, time.Minute)
	release := srv.HoldLists()
	defer release()
	s := startHome(t, 118, 30, o)
	s.sees("Later", "added today", "loading…")
}

func TestShuffleAndRepeat(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o, _ := withHistory(t)
	s := start(t, 118, 30, o)
	s.sees("5 albums")
	s.press("3")
	s.sees("Artists · 4 artists")
	s.press("S") // all of Aaa
	s.sees("Playing · 1 of 5")
	s.press("L")
	s.sees("The whole queue is repeated", "repeat all")
	s.press("L")
	s.sees("repeat track")
	s.press("2", "G", "S") // Fresh
	s.sees("Playing · 1 of 4", "Ddd · Fresh")
	s.press("6")
	orders := map[string]bool{}
	for range 40 { // an order can come twice
		s.press("S")
		time.Sleep(10 * time.Millisecond)
		orders[fmt.Sprint(strings.Split(s.now(), "\n")[2:6])] = true
	}
	if len(orders) < 2 {
		t.Errorf("shuffling changes nothing:\n%s", s.now())
	}
}

func TestShuffleEverything(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var as []subsonictest.Album
	for i := range 40 {
		as = append(as, subsonictest.Album{ID: fmt.Sprint(i), Title: fmt.Sprint("Album ", i), Artist: fmt.Sprint("Artist ", i%20), Tracks: []string{"A", "B", "C"}})
	}
	both := subsonictest.Album{ID: "both", Title: "Both", Artist: "Middle", Tracks: []string{"Shared"}}
	srv := subsonictest.New(t, time.Minute, append(as, both)...)
	dir := folder(t, time.Minute, both, subsonictest.Album{Title: "Mine", Artist: "Me", Tracks: []string{"Near"}})
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "queue.json")}
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Far", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token},
		{Name: "Disk", Type: config.TypeFolder, Path: dir}}}); err != nil {
		t.Fatal(err)
	}
	s := startHome(t, 118, 30, o)
	s.sees("added today")
	s.press("S")
	s.sees("Playing · shuffling Far + Disk")
	s.press("6")
	s.sees("50 tracks", "more will follow")
	s.press("G", "up", "up", "up", "enter") // near the end more are added
	s.sees("100 tracks")
	// A new start goes on with it, until everything has been there once.
	s.quit()
	s = startHome(t, 118, 30, o)
	s.press("6")
	s.sees("100 tracks", "more will follow")
	s.press("G", "enter")
	s.sees("122 tracks")
	s.quit()
	b, err := os.ReadFile(o.QueuePath)
	if err != nil {
		t.Fatal(err)
	}
	var kept player.Saved
	if err := json.Unmarshal(b, &kept); err != nil {
		t.Fatal(err)
	}
	seen, last, twice := map[string]bool{}, "", 0
	for _, x := range kept.Queue {
		if seen[x.Key()] {
			t.Errorf("%s of %s comes twice", x.Title, x.Album)
		}
		seen[x.Key()] = true
		if x.Artist == last {
			twice++
		}
		last = x.Artist
		if x.Album == "Both" && x.Library != "Disk" {
			t.Errorf("not the preferred copy: %+v", x)
		}
	}
	if twice > 6 { // at the very end only few artists are left
		t.Errorf("%d times the same artist twice in a row", twice)
	}
	// Playing an album ends it.
	s = start(t, 118, 30, o)
	s.sees("42 albums")
	s.press("enter")
	s.sees("Playing · 1 of 3")
	if strings.Contains(s.now(), "shuffling") {
		t.Error("still shuffling")
	}
}

func TestShuffleLeavesOutShortTracks(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")}
	short := folder(t, 40*time.Second, subsonictest.Album{Title: "Skits", Artist: "S", Tracks: []string{"Skit"}})
	long := folder(t, time.Minute, subsonictest.Album{Title: "Songs", Artist: "L", Tracks: []string{"Song", "Other"}})
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Short", Type: config.TypeFolder, Path: short}, {Name: "Long", Type: config.TypeFolder, Path: long}}}); err != nil {
		t.Fatal(err)
	}
	s := startHome(t, 118, 30, o)
	s.sees("Skits", "Songs")
	s.press("S")
	s.sees("Playing · shuffling Short + Long")
	s.press("6")
	s.sees("2 tracks, 2:00")

	s.press("s", "down", "down", "down")
	s.sees("‹ Under 1 minute ›")
	s.press("left")
	s.sees("‹ Under 30 seconds ›")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.ShuffleShortest != nil && *c.ShuffleShortest == 30 })
	s.press("left")
	s.sees("‹ Off ›", "tracks of any length")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.ShuffleShortest != nil && *c.ShuffleShortest == 0 })
	s.press("esc", "1", "S", "6")
	s.sees("3 tracks, 2:40")
}

func TestGainSettings(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")}
	if err := config.Save(o.ConfigPath, config.Config{Libraries: []config.Library{
		{Name: "Disk", Type: config.TypeFolder, Path: folder(t, time.Minute, subsonictest.Album{Title: "Songs", Artist: "L", Tracks: []string{"One"}})}}}); err != nil {
		t.Fatal(err)
	}
	s := start(t, 118, 30, o)
	s.sees("Songs")
	s.press("enter")
	s.sees("Playing")
	s.press("s", "down", "down")
	s.sees("Equal loudness          Off", "‹ 0 dB ›", "no effect while")
	s.press("up")
	s.press("right")
	s.sees("‹ Automatic ›", "ReplayGain values")
	s.press("down", "left", "left")
	s.sees("‹ -2 dB ›", "louder or quieter")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.ReplayGain == "auto" && c.ReplayGainBoost == -2 })
	s.press("esc")
	s.sees("Playing")
}

// withSlowLists opens New before its lists are there; release lets them come.
func withSlowLists(t *testing.T) (s *screen, release func()) {
	t.Helper()
	needMPV(t)
	_, _, options := invented(t, theme.Terminal{})
	arrive := make(chan struct{})
	release = sync.OnceFunc(func() { close(arrive) })
	lists := demo.ListenBrainz(pictureDay)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-arrive; lists.ServeHTTP(w, r) }))
	t.Cleanup(func() { release(); slow.Close() })
	o := options(nil)
	o.ListenBrainz = listenbrainz.At(slow.URL, slow.URL, "test")
	s = startHome(t, 100, 24, o)
	s.press("7")
	s.sees("Wishlist", "Fjordlys", "Joinery")
	return s, release
}

// New opens at its start, also when that arrives after the wishlist.
func TestNewStartsAtTheTop(t *testing.T) {
	t.Parallel()
	s, release := withSlowLists(t)
	release()
	s.sees("Saltmarsh Choir")
	s.press("i")
	s.sees("Saltmarsh Choir · why?", "This week")
}

// Whoever has moved in the list stays on the same row.
func TestNewStaysWhereTheUserIs(t *testing.T) {
	t.Parallel()
	s, release := withSlowLists(t)
	s.press("down")
	release()
	s.sees("New artists", "Joinery")
	s.press("i")
	s.sees("Echo Carpentry · why?")
}
