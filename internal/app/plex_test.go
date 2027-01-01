package app_test

import (
	"path/filepath"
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
