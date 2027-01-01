package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/plextest"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func plexAlbum(folder, title, artist string, tracks ...string) plextest.Album {
	return plextest.Album{Album: subsonictest.Album{Folder: folder, Title: title, Artist: artist, Tracks: tracks, Year: 2001}}
}

// firstPlex starts idelia without a config, and asks for a code.
func firstPlex(t *testing.T, srv *plextest.Server) (*screen, *app.Options, chan string) {
	t.Helper()
	needMPV(t)
	opened := make(chan string, 4)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), CacheDir: t.TempDir(), PlexAt: srv.URL,
		OpenLink: func(at string) error { opened <- at; return nil }}
	s := start(t, 100, 30, o)
	s.sees("Where is your music?", "Plex")
	s.press("right")
	s.sees("● Plex", "sees the password", "Get a code")
	s.press("enter", "enter")
	s.sees("A B 1 2", "plex.tv/link", "Waiting until", "[ Back ]")
	return s, &o, opened
}

func TestPlexSignIn(t *testing.T) {
	t.Parallel()
	srv := plextest.New(t, 30*time.Second, plexAlbum("", "Harbour", "Ann", "First", "Second"))
	s, o, opened := firstPlex(t, srv)
	if at := <-opened; at != plex.Link {
		t.Errorf("opened %q", at)
	}
	srv.Type()
	s.sees("1 Home")
	s.press("2")
	s.sees("Harbour", "First")
	s.press("enter")
	s.sees("Playing · 1 of 2")
	s.runs(1)
	c := mustLoad(t, o.ConfigPath)
	l := c.Libraries[0]
	if l.Name != "Attic" || l.Type != config.TypePlex || l.URL != srv.URL || l.Host != plextest.ID || l.Key == "" || l.Device == "" || l.Token != "" {
		t.Errorf("%+v", l)
	}
	s.quit()

	// The next start needs neither a code nor plex.tv.
	srv.SetAway(true)
	s = start(t, 100, 30, *o)
	s.sees("Harbour", "First")
}

func TestPlexPlaces(t *testing.T) {
	t.Parallel()
	srv := plextest.New(t, 30*time.Second, plexAlbum("", "Harbour", "Ann", "First"), plexAlbum("Tidy", "Lanterns", "Bo", "Third"))
	s, o, _ := firstPlex(t, srv)
	srv.Type()
	s.sees("Attic · all music", "Attic · Music", "Attic · Tidy")
	s.press("down", "down", "enter")
	s.sees("1 Home")
	s.press("2")
	s.sees("Lanterns")
	s.loses("Harbour")
	if l := mustLoad(t, o.ConfigPath).Libraries[0]; l.Name != "Tidy" || l.Folder != "Tidy" {
		t.Errorf("%+v", l)
	}
}

func TestPlexProblems(t *testing.T) {
	t.Parallel()
	srv := plextest.New(t, 30*time.Second, plexAlbum("", "Harbour", "Ann", "First"))
	srv.SetLeft(time.Second)
	s, _, _ := firstPlex(t, srv)
	s.sees("Nobody typed the code in time")
	srv.SetLeft(time.Hour)
	srv.SetAway(true)
	s.press("enter")
	s.sees("plex.tv answered")
	srv.SetAway(false)
	s.press("enter")
	s.sees("A B 1 2")
	s.press("esc")
	s.sees("Stopped", "Get a code")

	// No server of their own.
	srv.SetHosts(srv.Host("A friend's", "x", false))
	s.press("down", "enter")
	s.sees("A B 1 2")
	srv.Type()
	s.sees("no server of your own")

	// One that can't be reached where Plex says.
	h := srv.Host("Attic", plextest.ID, true)
	h["connections"] = []map[string]any{{"uri": "http://127.0.0.1:1", "protocol": "http", "local": true}}
	srv.SetHosts(h)
	s.press("enter")
	s.sees("A B 1 2")
	srv.Type()
	s.sees("Type its address")
	s.paste(subsonictest.New(t, time.Second).URL)
	s.press("enter")
	s.sees("doesn't answer like a Plex server")
	for range 30 {
		s.press("backspace")
	}
	s.paste(srv.URL)
	s.press("enter")
	s.sees("1 Home")
	s.press("2")
	s.sees("Harbour")
}

// An album that is on Plex, on another server and in a folder is listed once.
func TestPlexBesideOthers(t *testing.T) {
	t.Parallel()
	needMPV(t)
	same := subsonictest.Album{ID: "x", Title: "Harbour", Artist: "Ann", Tracks: []string{"First", "Second"}}
	dir := folder(t, 30*time.Second, same)
	far := subsonictest.New(t, 30*time.Second, same)
	srv := plextest.New(t, 30*time.Second, plexAlbum("", "Harbour", "Ann", "First", "Second"), plexAlbum("", "Only there", "Bo", "Third"))
	d := plex.NewDevice()
	srv.Enter(d.ID, d.Key)
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), CacheDir: t.TempDir(), PlexAt: srv.URL}
	if err := config.Save(o.ConfigPath, config.Config{PreferCopy: "server", Libraries: []config.Library{
		{Name: "Attic", Type: config.TypePlex, URL: srv.URL, Host: plextest.ID, Device: d.ID, Key: d.Key},
		{Name: "Far", Type: config.TypeSubsonic, URL: far.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token},
		{Name: "Disk", Type: config.TypeFolder, Path: dir}}}); err != nil {
		t.Fatal(err)
	}
	s := start(t, 120, 30, o)
	s.sees("Harbour", "Only there", "2 albums")
	s.sees("Attic")
	if n := strings.Count(s.now(), "Harbour"); n > 2 { // the list, and the title beside it
		t.Errorf("Harbour is there %d times:\n%s", n, s.now())
	}
	// A file that is gone is passed over, and the message helps.
	srv.Lose(plextest.TrackKey(1, 1))
	s.press("down", "enter")
	s.sees("let Plex scan")
	// Access that was taken back: the others go on.
	srv.Forget()
	s.press("up", "enter")
	s.runs(1)
}

// withPlex returns options with a Plex library that is signed in.
func withPlex(t *testing.T, srv *plextest.Server) app.Options {
	t.Helper()
	d := plex.NewDevice()
	srv.Enter(d.ID, d.Key)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "queue.json"), PlexAt: srv.URL}
	if err := config.Save(o.ConfigPath, config.Config{MixAhead: 10, MixBatch: 15, Libraries: []config.Library{
		{Name: "Attic", Type: config.TypePlex, URL: srv.URL, Host: plextest.ID, Device: d.ID, Key: d.Key}}}); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestPlexPlaylists(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := plextest.New(t, time.Minute, plexAlbum("", "Harbour", "Ann", "One", "Two", "Three"))
	srv.SetPlaylists(plextest.Playlist{ID: "77", Name: "Mine", Tracks: []string{"1001", "1002", "1003"}}, plextest.Playlist{ID: "78", Name: "Rules", Smart: true, Tracks: []string{"1002"}})
	has := func(id string, want ...string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !slices.Equal(srv.Playlist(id), want); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("the server has %q, want %q", srv.Playlist(id), want)
			}
		}
	}
	s := startHome(t, 118, 30, withPlex(t, srv))
	s.press("4")
	s.sees("2 playlists", "Mine", "3 tracks", "Rules", "read-only")
	s.press("right")
	s.sees("Three")
	s.press("J")
	has("77", "Mine", "1002", "1001", "1003")
	s.loses("saving…")
	s.press("x")
	has("77", "Mine", "1002", "1003")
	s.loses("saving…")
	s.press("enter")
	s.sees("Playing · 2 of 2")
	s.press("esc", "down")
	s.sees("2 playlists")
	s.press("D")
	s.sees("Rules can't be changed")
	s.press("N")
	s.sees("Name of the new playlist on Attic")
	s.press("q", "enter")
	s.sees("3 playlists")
	has("q", "q")
	s.press("2")
	s.sees("Harbour")
	s.press("P")
	s.sees("Add Harbour to")
	s.press("down", "down", "enter")
	s.sees("Harbour")
	for end := time.Now().Add(5 * time.Second); len(srv.Playlist("q"))+len(srv.Playlist("77")) != 1+3+3; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not added: %q %q", srv.Playlist("q"), srv.Playlist("77"))
		}
	}
}

func TestPlexRadioAndLyrics(t *testing.T) {
	t.Parallel()
	needMPV(t)
	near := []string{"Near 1", "Near 2", "Near 3", "Near 4", "Near 5", "Near 6"}
	var as []plextest.Album
	for _, a := range artists(append([]string{"Seed"}, near...)...) {
		a.Lyrics = []subsonictest.Line{{At: 0, Text: "Begin"}, {At: 50 * time.Second, Text: "End"}}
		as = append(as, plextest.Album{Album: a})
	}
	srv := plextest.New(t, time.Minute, as...)
	srv.SetSimilar("Seed", near...)
	s := startHome(t, 130, 30, withPlex(t, srv))
	s.press("3")
	s.sees("7 artists")
	s.press("G", "R")
	s.sees("radio like Seed", "with 6 similar artists")
	s.press("2", "g", "enter", "6", "tab")
	s.sees("Lyrics · ", "▸ Begin")
	srv.SetWordless(true)
	s.press("tab", "2", "down", "enter", "6", "tab")
	s.sees("can't load them now")
}

func TestPlexScan(t *testing.T) {
	t.Parallel()
	srv := plextest.New(t, time.Minute, plexAlbum("", "Harbour", "Ann", "One"))
	o := withPlex(t, srv)
	o.CheckEvery = 50 * time.Millisecond
	s := start(t, 118, 30, o)
	s.sees("Harbour", "1 album")
	time.Sleep(200 * time.Millisecond) // it notes the last scan
	srv.Add(plexAlbum("", "Lanterns", "Bo", "Two"))
	srv.Scanned()
	s.sees("Lanterns", "2 albums")
}
