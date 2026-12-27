package app_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/suggest"
)

// withApart has the server's library Main, and New kept apart.
func withApart(t *testing.T, srv *subsonictest.Server, change ...func(*config.Config)) app.Options {
	t.Helper()
	o := withServer(t, srv)
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	apart := c.Libraries[0]
	c.Libraries[0].Folder = "Main"
	apart.Name, apart.Folder, apart.Apart = "Try", "New", true
	c.Libraries = append(c.Libraries, apart)
	for _, f := range change {
		f(&c)
	}
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestLibraryKeptApart(t *testing.T) {
	t.Parallel()
	needMPV(t)
	as := artists("Alpha")
	try := subsonictest.Album{ID: "try", Title: "Debut 7", Artist: "Stranger", Tracks: []string{"Hit 7"}, Folder: "New", Created: time.Now()}
	srv := subsonictest.New(t, time.Minute, append(as, try)...)
	srv.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "New this week", Tracks: []string{"try-1"}})
	o := withApart(t, srv)
	s := startHome(t, 130, 40, o)

	// It isn't on Home, in the lists, in searches, or in what is shuffled.
	s.sees("Alpha album", "● Far", "○ Try")
	never := func(where string) {
		t.Helper()
		if f := s.now(); strings.Contains(f, "Stranger") || strings.Contains(f, "○ All") || strings.Contains(f, "● All") {
			t.Errorf("%s:\n%s", where, f)
		}
	}
	never("Home")
	s.press("2")
	s.sees("3 albums")
	never("albums")
	s.press("3")
	s.sees("1 artist")
	s.press("5", "Hit", "enter")
	s.sees("Nothing found")
	never("search")
	s.press("esc", "1", "S")
	s.sees("Playing")
	s.press("6")
	s.sees("24 tracks") // all of Alpha
	never("queue")

	// The playlists of the server are there once, and w asks for the album of
	// a track to try, wherever it is.
	s.press("4")
	s.sees("New this week", "1 playlist")
	s.press("right")
	s.sees("Hit 7", "want the album")
	s.press("w")
	s.sees("Stranger – Debut 7 is on your wishlist")
	s.press("w")
	s.sees("Stranger – Debut 7 is off your wishlist")

	// By itself it is a library like others.
	s.press("2", "v")
	s.sees("● Try", "○ Far", "Stranger", "1 album,", "Hit 7", "want the album")
	s.press("enter")
	s.sees("Hit 7", "1 of 1")
	s.press("6")
	s.sees("─ Queue", "want the album")
	s.press("w")
	s.sees("is on your wishlist")
	s.press("2")
	s.sees("1 album,")
	kept(t, filepath.Join(filepath.Dir(o.QueuePath), "reactions.json"), `"Album":"Debut 7"`)
	s.press("v")
	s.sees("● Far", "3 albums")
	s.press("s")
	s.sees("1 album, kept apart")
	s.press("esc")

	// The album comes into the other library: the wish has come true.
	kept(t, filepath.Join(filepath.Dir(o.QueuePath), "reactions.json"), `"Album":"Debut 7"`)
	got := try
	got.ID, got.Folder, got.Tracks = "got", "", []string{"Intro", "Hit 7"}
	srv.Drop(got)
	srv.Scan()
	s.press("r")
	s.sees("From your wishlist, in your library now: Stranger")
}

func TestWrongFolder(t *testing.T) {
	t.Parallel()
	o := withApart(t, subsonictest.New(t, time.Minute, artists("Alpha")...))
	s := startHome(t, 160, 30, o) // there is no library New
	s.sees("✕ Try", "Alpha album", `has no library "New"`, "it has: Main")
}

func TestHandOver(t *testing.T) {
	t.Parallel()
	needMPV(t)
	z := &services{}
	lb := httptest.NewServer(z)
	defer lb.Close()
	dir := t.TempDir()
	out, fail := filepath.Join(dir, "out"), filepath.Join(dir, "fail")
	script := filepath.Join(dir, "take it") // with a space: there is no shell
	if err := os.WriteFile(script, []byte(`#!/bin/sh
if [ -e "$2/fail" ]; then echo "first line" >&2; echo "the other computer is off" >&2; exit 3; fi
cat > "$2/new" && echo x >> "$2/runs" && mv "$2/new" "$2/$1"
`), 0o700); err != nil {
		t.Fatal(err)
	}
	last := func() (m suggest.Message) {
		b, _ := os.ReadFile(out)
		_ = json.Unmarshal(b, &m)
		return m
	}
	runs := func() int { b, _ := os.ReadFile(filepath.Join(dir, "runs")); return strings.Count(string(b), "x") }
	titles := func(m suggest.Message) (ts []string) {
		for _, t := range m.Tracks {
			ts = append(ts, t.Title)
		}
		slices.Sort(ts)
		return ts
	}

	srv := subsonictest.New(t, time.Minute, append(artists("Alpha"),
		// One of the week's tracks is here to try, and one on a compilation.
		subsonictest.Album{ID: "try", Title: "Debut 0", Artist: "Newcomer 0", Tracks: []string{"Hit 0"}, Folder: "New"},
		subsonictest.Album{ID: "va", Title: "Many", Artist: "Various Artists", By: "Newcomer 1", Tracks: []string{"Hit 1"}})...)
	o := withApart(t, srv, func(c *config.Config) {
		c.ListenBrainz = "me"
		c.Suggestions.HandOver = []string{script, "out", dir}
	})
	o.ListenBrainz = listenbrainz.At(lb.URL, lb.URL, "test")
	o.CheckEvery = 100 * time.Millisecond
	links := make(chan string, 9)
	o.OpenLink = func(l string) error { links <- l; return nil }
	until := func(what string, ok func(suggest.Message) bool) {
		t.Helper()
		for end := time.Now().Add(8 * time.Second); !ok(last()); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: %+v", what, last())
			}
		}
	}

	s := startHome(t, 150, 40, o)
	s.press("7")
	s.sees("to try, in Try · like Alpha", "in your library")
	until("the list", func(m suggest.Message) bool { return slices.Equal(titles(m), []string{"Hit 0"}) })
	m := last()
	if x := m.Tracks[0]; m.Version != 1 || m.Week != suggest.Monday(time.Now()).Format(time.DateOnly) || x.Artist != "Newcomer 0" || x.Album != "Debut 0" || x.Seconds != 200 || x.Recording != "n0-hit" || x.Year != 1990 {
		t.Errorf("%+v", m)
	}
	b, _ := os.ReadFile(out)
	for _, want := range []string{`"wishes":[]`, `"hidden":[]`, `"owned":[]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}

	// What is there plays; other things open in the browser.
	s.press("g", "enter")
	s.sees("Playing", "Hit 0  Newcomer 0")
	if len(links) != 0 {
		t.Error("opened", <-links)
	}

	// Changes in a row are one message. The one that fails comes later.
	n := runs()
	s.press("w", "down", "down", "w")
	until("wishes", func(m suggest.Message) bool { return len(m.Wishes) == 2 })
	if got := runs(); got > n+2 { // two if the first tick fell in between
		t.Errorf("ran %d times", got-n)
	}
	if err := os.WriteFile(fail, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.press("g", "x")
	s.sees("Newcomer 0 won't be suggested", "couldn't be handed over; idelia tries again later: the other computer is off")
	if err := os.Remove(fail); err != nil {
		t.Fatal(err)
	}
	until("hidden", func(m suggest.Message) bool {
		return slices.Equal(m.Hidden, []string{"newcomer 0"}) && len(m.Tracks) == 0
	})

	// The album of a track to try is owned now, and so is a wish.
	srv.Drop(subsonictest.Album{ID: "got", Title: "Debut 0", Artist: "Newcomer 0", Tracks: []string{"Hit 0", "More"}})
	srv.Scan()
	until("owned", func(m suggest.Message) bool {
		return len(m.Owned) == 1 && m.Owned[0].Title == "Hit 0" && !slices.ContainsFunc(m.Wishes, func(w suggest.Album) bool { return w.Album == "Debut 0" })
	})
	s.quit()

	// Nothing new: a new start doesn't run it. While a library can't be read,
	// nothing is handed over.
	n = runs()
	s = startHome(t, 150, 40, o)
	s.press("7")
	s.sees("in your library", "Alpha Returns")
	time.Sleep(300 * time.Millisecond)
	if runs() != n {
		t.Errorf("ran again: %+v", last())
	}
	s.quit()
	srv.SetDown(true)
	if err := os.Remove(filepath.Join(filepath.Dir(o.QueuePath), "handed.json")); err != nil {
		t.Fatal(err)
	}
	s = startHome(t, 150, 40, o)
	s.sees("✕ Far")
	time.Sleep(300 * time.Millisecond)
	if runs() != n {
		t.Errorf("ran without the library: %+v", last())
	}
	srv.SetDown(false)
	until("the library is back", func(suggest.Message) bool { return runs() == n+1 })
}
