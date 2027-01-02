package plex_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/plextest"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

var ctx = context.Background()

// clock is a time that tests can change.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.at = c.at.Add(d); c.mu.Unlock() }

func album(title, artist string, tracks ...string) plextest.Album {
	return plextest.Album{Album: subsonictest.Album{Title: title, Artist: artist, Tracks: tracks}}
}

// signedIn returns a client that has signed in, and the file of its access.
func signedIn(t *testing.T, s *plextest.Server) (*plex.Client, plex.Account, string, *clock) {
	t.Helper()
	c := &clock{at: time.Now()}
	s.SetNow(c.now)
	a := plex.Account{Device: plex.NewDevice(), At: s.URL, Now: c.now}
	code, err := a.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.Type()
	token, err := a.Typed(ctx, code)
	if err != nil || token == "" {
		t.Fatal(token, err)
	}
	hs, err := a.Hosts(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "access.json")
	x := plex.NewAccess(a, hs[0].ID, file)
	x.Start(hs[0].Token)
	l, err := plex.New("Plex", s.URL, x)
	if err != nil {
		t.Fatal(err)
	}
	return l, a, file, c
}

func again(t *testing.T, s *plextest.Server, a plex.Account, file string) *plex.Client {
	t.Helper()
	l, err := plex.New("Plex", s.URL, plex.NewAccess(a, plextest.ID, file))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestCode(t *testing.T) {
	s := plextest.New(t, time.Second)
	c := &clock{at: time.Now()}
	s.SetNow(c.now)
	a := plex.Account{Device: plex.NewDevice(), At: s.URL, Now: c.now}
	code, err := a.Begin(ctx)
	if err != nil || code.Text != plextest.Code || !code.Until.After(c.now()) {
		t.Fatalf("%+v %v", code, err)
	}
	if token, err := a.Typed(ctx, code); token != "" || err != nil {
		t.Errorf("before it is typed: %q %v", token, err)
	}
	other := plex.Account{Device: plex.Device{ID: a.Device.ID, Key: plex.NewDevice().Key}, At: s.URL, Now: c.now}
	s.Type()
	if token, err := other.Typed(ctx, code); token != "" || !errors.Is(err, music.ErrRefused) {
		t.Errorf("with another key: %q %v", token, err)
	}
	if token, err := a.Typed(ctx, code); token == "" || err != nil {
		t.Errorf("after it is typed: %q %v", token, err)
	}
	c.add(time.Hour)
	if _, err := a.Typed(ctx, code); !errors.Is(err, plex.ErrExpired) {
		t.Errorf("too late: %v", err)
	}
	s.SetAway(true)
	if _, err := a.Begin(ctx); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("plex.tv is away: %v", err)
	}
}

func TestHosts(t *testing.T) {
	s := plextest.New(t, time.Second)
	a := plex.Account{Device: plex.NewDevice(), At: s.URL}
	code, _ := a.Begin(ctx)
	s.Type()
	token, _ := a.Typed(ctx, code)
	s.SetHosts(s.Host("A friend's", "x", false), s.Host("Attic\x1b[2J", plextest.ID, true), map[string]any{"name": "Phone", "provides": "player", "owned": true})
	hs, err := a.Hosts(ctx, token)
	if err != nil || len(hs) != 1 || hs[0].Name != "Attic[2J" || !slices.Equal(hs[0].Addresses, []string{s.URL, "https://away.invalid"}) {
		t.Fatalf("%+v %v", hs, err)
	}
	if id, err := plex.Is(ctx, hs[0].Addresses[0]); id != plextest.ID || err != nil {
		t.Errorf("%q %v", id, err)
	}
	if _, err := plex.Is(ctx, subsonictest.New(t, time.Second).URL); err == nil {
		t.Error("another server is taken for Plex")
	}
}

// Access is renewed after some days without anyone waiting, and lives on in its
// file.
func TestRenewedEarly(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a"))
	l, a, file, c := signedIn(t, s)
	if err := l.Check(ctx); err != nil || s.Renewed() != 0 {
		t.Fatal(err, s.Renewed())
	}
	c.add(30 * 24 * time.Hour)
	s.SetAway(true)
	if err := again(t, s, a, file).Check(ctx); err != nil {
		t.Errorf("plex.tv is away, and the access still works: %v", err)
	}
	for end := time.Now().Add(5 * time.Second); len(s.Calls("GET /api/v2/auth/nonce")) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it doesn't try to renew")
		}
	}
	s.SetAway(false)
	l = again(t, s, a, file)
	for range 20 {
		if err := l.Check(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(5 * time.Second); len(s.Calls("GET /api/v2/resources")) < 2; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it isn't renewed")
		}
	}
	time.Sleep(50 * time.Millisecond)
	if err := again(t, s, a, file).Check(ctx); err != nil || s.Renewed() != 1 {
		t.Errorf("renewed %d times; %v", s.Renewed(), err)
	}
}

// The server doesn't accept the access any more.
func TestRenewedLate(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a"))
	_, a, file, c := signedIn(t, s)
	c.add(40 * 24 * time.Hour)
	s.Revoke()
	s.SetAway(true)
	l := again(t, s, a, file)
	if err := l.Check(ctx); !errors.Is(err, music.ErrUnreachable) || !strings.Contains(err.Error(), "plex.tv") {
		t.Errorf("without plex.tv: %v", err)
	}
	s.SetAway(false)
	c.add(time.Minute)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := l.Check(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := s.Renewed(); n != 1 {
		t.Errorf("renewed %d times for 20 requests", n)
	}
	// The file is lost: the key is enough.
	if err := again(t, s, a, filepath.Join(t.TempDir(), "none")).Check(ctx); err != nil {
		t.Error(err)
	}
	// The server isn't in the account any more.
	s.SetHosts()
	if err := again(t, s, a, filepath.Join(t.TempDir(), "none")).Check(ctx); !errors.Is(err, music.ErrRefused) {
		t.Error(err)
	}
}

func TestAccessTakenBack(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a"))
	l, _, _, _ := signedIn(t, s)
	s.Revoke() // only the access: the key gets a new one
	if err := l.Check(ctx); err != nil || s.Renewed() != 1 {
		t.Fatal(err, s.Renewed())
	}
	s.Forget()
	for range 5 {
		if err := l.Check(ctx); !errors.Is(err, music.ErrRefused) {
			t.Fatal(err)
		}
	}
	if n := len(s.Calls("GET /api/v2/auth/nonce")); n > 2 {
		t.Errorf("plex.tv was asked %d times", n)
	}
}

func TestAlbums(t *testing.T) {
	added := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	var as []plextest.Album
	for i := range 5000 {
		a := album(fmt.Sprintf("Album\x1b[2J %d", i), "Ann", "x", "y")
		if i == 1 {
			a.Year, a.Genres, a.Created, a.Plays, a.Played = 1999, []string{"Rock", "Folk"}, added, 3, added.Add(time.Hour)
		}
		if i%2 == 1 {
			a.Folder = "More"
		}
		as = append(as, a)
	}
	s := plextest.New(t, time.Second, as...)
	l, _, _, _ := signedIn(t, s)
	var got []music.Album
	shown := 0
	if err := l.Albums(ctx, func(p []music.Album) { got = p; shown++ }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5000 || shown < 6 || got[0].Title != "Album[2J 0" || got[0].Tracks != 2 || !got[0].Played.IsZero() {
		t.Fatalf("%d albums, shown %d times; %+v", len(got), shown, got[0])
	}
	if n := s.Most(); n > 4 {
		t.Errorf("%d requests at once", n)
	}
	if err := l.In("More").Albums(ctx, func(p []music.Album) { got = p }); err != nil {
		t.Fatal(err)
	}
	a := got[0]
	if len(got) != 2500 || a.ID != plextest.Key(1) || a.Artist != "Ann" || a.Year != 1999 || !slices.Equal(a.Genres, []string{"Rock", "Folk"}) ||
		!a.Added.Equal(added) || !a.Changed.Equal(added) || a.Plays != 3 || !a.Played.Equal(added.Add(time.Hour)) {
		t.Errorf("%d %+v", len(got), a)
	}
	if err := l.In("Nowhere").Albums(ctx, func([]music.Album) {}); err == nil || !strings.Contains(err.Error(), "Music, More") {
		t.Error(err)
	}
}

func TestNoMusic(t *testing.T) {
	s := plextest.New(t, time.Second)
	l, _, _, _ := signedIn(t, s)
	called := false
	if err := l.Albums(ctx, func(p []music.Album) { called = len(p) == 0 }); err != nil || !called {
		t.Error(err, called)
	}
}

func TestTracks(t *testing.T) {
	x := album("One", "Ann", "a", "b", "c")
	x.Suffix, x.By, x.Loud = "flac", "Ann & Bo", []float64{-8, -14}
	s := plextest.New(t, 90*time.Second, album("Other", "Bo", "z"), x)
	l, _, _, _ := signedIn(t, s)
	ts, err := l.Tracks(ctx, plextest.Key(1))
	if err != nil || len(ts) != 3 {
		t.Fatal(ts, err)
	}
	a := ts[1]
	if a.ID != plextest.TrackKey(1, 2) || a.Title != "b" || a.Artist != "Ann & Bo" || a.Album != "One" || a.AlbumID != plextest.Key(1) || a.Number != 2 ||
		a.Length != 90*time.Second || a.Library != "Plex" || a.Format != "FLAC" || !a.Lossless {
		t.Errorf("%+v", a)
	}
	// Plex gives both tracks the album's gain; the quiet one gets its own.
	if a.TrackGain == nil || math.Abs(a.TrackGain.DB+4) > 0.01 || a.TrackGain.Peak != 0.5 || a.AlbumGain == nil || math.Abs(a.AlbumGain.DB+10) > 0.01 {
		t.Errorf("%+v %+v", a.TrackGain, a.AlbumGain)
	}
	if ts[2].TrackGain != nil || ts[2].AlbumGain != nil {
		t.Error("gains without a measurement")
	}
	found, err := l.Search(ctx, "bo")
	if err != nil || len(found) != 1 || found[0].Title != "z" {
		t.Errorf("%+v %v", found, err)
	}
	for _, bad := range []string{"", "1/../2", "1,2", "999999"} {
		if _, err := l.Tracks(ctx, bad); err == nil {
			t.Errorf("tracks of %q", bad)
		}
	}
}

// By title first, then by artist; each once, and only from the chosen library.
func TestSearch(t *testing.T) {
	more := album("Three", "Night", "x")
	more.Folder = "More"
	s := plextest.New(t, time.Second, album("One", "Night", "a", "Night bus"), album("Two", "Ann", "Good night"), more)
	l, _, _, _ := signedIn(t, s)
	titles := func(l *plex.Client) (out []string) {
		ts, err := l.Search(ctx, "night")
		if err != nil {
			t.Error(err)
		}
		for _, x := range ts {
			out = append(out, x.Title)
		}
		return out
	}
	if got := titles(l); !slices.Equal(got, []string{"Night bus", "Good night", "a", "x"}) {
		t.Errorf("everywhere: %q", got)
	}
	if got := titles(l.In("More")); !slices.Equal(got, []string{"x"}) {
		t.Errorf("in one library: %q", got)
	}
	if ts, err := l.Search(ctx, "nothing like it"); len(ts) != 0 || err != nil {
		t.Error(ts, err)
	}
}

func TestBrokenLoudness(t *testing.T) {
	x := album("One", "Ann", "a", "b")
	x.Loud = []float64{33, -14} // a broken file: -51 dB for the album
	s := plextest.New(t, time.Second, x)
	l, _, _, _ := signedIn(t, s)
	ts, err := l.Tracks(ctx, plextest.Key(0))
	if err != nil || ts[1].AlbumGain != nil || ts[1].TrackGain == nil {
		t.Errorf("%+v %v", ts, err)
	}
}

func TestSource(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a", "b"))
	l, a, _, _ := signedIn(t, s)
	src, err := l.Source(music.Track{ID: plextest.TrackKey(0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.Get(src)
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatal(r, err)
	}
	r.Body.Close()
	s.Lose(plextest.TrackKey(0, 2))
	if _, err := l.Source(music.Track{ID: plextest.TrackKey(0, 2)}); err == nil || !strings.Contains(err.Error(), "scan") || errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a file that is gone: %v", err)
	}
	s.SetDown(true)
	_, err = l.Source(music.Track{ID: plextest.TrackKey(0, 1)})
	if !errors.Is(err, music.ErrUnreachable) || strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), a.Device.ID) {
		t.Errorf("the server is away: %v", err)
	}
	s.Close()
	if err := l.Check(ctx); !errors.Is(err, music.ErrUnreachable) || strings.Contains(err.Error(), "http://") {
		t.Errorf("nothing is there: %v", err)
	}
}

func TestBusy(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a"))
	l, _, _, _ := signedIn(t, s)
	s.SetBusy(2, "")
	if err := l.Check(ctx); err != nil {
		t.Error(err)
	}
	s.SetBusy(1, "300")
	start := time.Now()
	if err := l.Check(ctx); !errors.Is(err, music.ErrUnreachable) || time.Since(start) > time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

func TestPlaysAndCover(t *testing.T) {
	x := album("One", "Ann", "a")
	x.Cover = []byte("picture")
	s := plextest.New(t, time.Second, x)
	l, _, _, _ := signedIn(t, s)
	id := plextest.TrackKey(0, 1)
	if at, err := l.LastPlayed(ctx, id); err != nil || !at.IsZero() {
		t.Error(at, err)
	}
	if err := errors.Join(l.Playing(ctx, id), l.Played(ctx, id, time.Now())); err != nil || s.Count(id) != 1 {
		t.Error(err, s.Count(id))
	}
	if at, err := l.LastPlayed(ctx, id); err != nil || at.IsZero() {
		t.Error(at, err)
	}
	ts, _ := l.Tracks(ctx, plextest.Key(0))
	if b, err := l.Cover(ctx, ts[0]); string(b) != "picture" {
		t.Error(b, err)
	}
	if _, err := l.Cover(ctx, music.Track{Cover: "http://elsewhere/x"}); err == nil {
		t.Error("a cover from elsewhere")
	}
}

func TestAddress(t *testing.T) {
	for typed, want := range map[string]string{"nas": "http://nas:32400", "nas:1234": "http://nas:1234", "https://x.plex.direct:32400/web/index.html#!/": "https://x.plex.direct:32400", "https://plex.example.com": "https://plex.example.com"} {
		if got, err := plex.CleanAddress(typed); got != want || err != nil {
			t.Errorf("%s: %q %v", typed, got, err)
		}
	}
}
