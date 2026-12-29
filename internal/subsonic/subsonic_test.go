package subsonic_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

var ctx = context.Background()

func client(t *testing.T, address, password string) (*subsonic.Client, subsonic.Credentials) {
	t.Helper()
	cred := subsonic.NewCredentials(subsonictest.User, password)
	c, err := subsonic.New("Home", address, cred)
	if err != nil {
		t.Fatal(err)
	}
	return c, cred
}

func TestSignIn(t *testing.T) {
	s := subsonictest.New(t, time.Second)
	c, cred := client(t, s.URL, subsonictest.Password)
	if kind, err := c.Ping(ctx); err != nil || kind != "navidrome" {
		t.Fatalf("%q %v", kind, err)
	}
	if strings.Contains(fmt.Sprint(cred), subsonictest.Password) {
		t.Error("the credentials hold the password")
	}
	if again := subsonic.NewCredentials(subsonictest.User, subsonictest.Password); again.Salt == cred.Salt {
		t.Error("the same salt twice")
	}
	c, _ = client(t, s.URL, "wrong")
	if _, err := c.Ping(ctx); !errors.Is(err, subsonic.ErrRefused) {
		t.Errorf("wrong password: %v", err)
	}
}

func TestAlbumsInPages(t *testing.T) {
	var as []subsonictest.Album
	for i := range 1203 {
		as = append(as, subsonictest.Album{ID: fmt.Sprint(i), Title: fmt.Sprintf("Album\x1b[2J %d", i), Artist: "A", Year: 1999, Tracks: []string{"x", "y"}})
	}
	c, _ := client(t, subsonictest.New(t, 2*time.Second, as...).URL, subsonictest.Password)
	var sizes []int
	var got []music.Album
	if err := c.Albums(ctx, func(p []music.Album) { sizes = append(sizes, len(p)); got = p }); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sizes) != "[500 1000 1203 1203]" {
		t.Errorf("shown %v", sizes)
	}
	if want := (music.Album{ID: "1202", Title: "Album[2J 1202", Artist: "A", Year: 1999, Tracks: 2, Length: 4 * time.Second}); !reflect.DeepEqual(got[1202], want) {
		t.Errorf("got %+v", got[1202])
	}
}

func TestTracksAndSearch(t *testing.T) {
	s := subsonictest.New(t, 3*time.Second, subsonictest.Album{ID: "a", Title: "T", Artist: "A", Tracks: []string{"one two", "two"}})
	c, _ := client(t, s.URL, subsonictest.Password)
	ts, err := c.Tracks(ctx, "a")
	want := music.Track{ID: "a-2", Title: "two", Artist: "A", Album: "T", AlbumID: "a", Disc: 1, Number: 2, Length: 3 * time.Second, Library: "Home", Format: "MP3", Cover: "al-a"}
	if err != nil || len(ts) != 2 || !reflect.DeepEqual(ts[1], want) {
		t.Fatalf("%+v %v", ts, err)
	}
	if _, err := c.Tracks(ctx, "zzz"); err == nil || !strings.Contains(err.Error(), "Album not found") {
		t.Errorf("unknown album: %v", err)
	}
	f, err := c.Search(ctx, "one & two")
	if err != nil || len(f) != 1 || f[0].AlbumID != "a" {
		t.Errorf("%+v %v", f, err)
	}
	if q := s.Requests("search3")[0].URL.Query().Get("query"); q != "one & two" {
		t.Errorf("searched for %q", q)
	}
}

func TestReportPlays(t *testing.T) {
	s := subsonictest.New(t, time.Second)
	c, _ := client(t, s.URL, subsonictest.Password)
	if err := errors.Join(c.Playing(ctx, "a-1"), c.Played(ctx, "a-1", time.UnixMilli(1700000000123))); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"false", "true"} {
		if q := s.Requests("scrobble")[i].URL.Query(); q.Get("id") != "a-1" || q.Get("submission") != want {
			t.Errorf("report %d: %v", i, q)
		}
	}
}

func TestSourceOpens(t *testing.T) {
	s := subsonictest.New(t, time.Second, subsonictest.Album{ID: "a", Tracks: []string{"x"}})
	c, _ := client(t, s.URL, subsonictest.Password)
	u, _ := c.Source(music.Track{ID: "a-1"})
	r, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || r.Header.Get("Content-Type") == "application/json" {
		t.Errorf("%s %s", r.Status, r.Header.Get("Content-Type"))
	}
}

func TestErrorsHoldNoCredentials(t *testing.T) {
	block := make(chan struct{})
	serve := func(h http.HandlerFunc) string {
		s := httptest.NewServer(h)
		t.Cleanup(s.Close)
		return s.URL
	}
	gone := httptest.NewServer(nil)
	gone.Close()
	for name, address := range map[string]string{
		"down":         gone.URL,
		"no such host": "http://nowhere.invalid",
		"error":        serve(func(w http.ResponseWriter, r *http.Request) { http.Error(w, r.URL.String(), 500) }),
		"not one":      serve(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>"+r.URL.String()) }),
		"loop":         serve(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, r.URL.String(), 302) }),
		"slow":         serve(func(w http.ResponseWriter, r *http.Request) { <-block }),
	} {
		c, cred := client(t, address, "secret")
		cx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		_, err := c.Ping(cx)
		cancel()
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		for _, bad := range []string{cred.Token, cred.Salt, "secret", "rest/ping"} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	close(block)
}

func TestCleanAddress(t *testing.T) {
	for in, want := range map[string]string{
		"nas:4533": "http://nas:4533", " https://music.example.com/ ": "https://music.example.com",
		"http://nas:4533/app/": "http://nas:4533", "http://nas:4533/app/#/album": "http://nas:4533", "https://x.org/music/": "https://x.org/music",
	} {
		if got, err := subsonic.CleanAddress(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://", "http://me:pw@nas"} {
		if got, err := subsonic.CleanAddress(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}

func TestExposed(t *testing.T) {
	for in, want := range map[string]bool{
		"https://music.example.com": false, "http://music.example.com": true, "http://8.8.8.8": true,
		"nas:4533": false, "http://192.168.1.2:4533": false, "http://100.100.1.1": false, "http://nas.local": false, "localhost:4533": false,
	} {
		if got := subsonic.Exposed(in); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestLastPlayedAndCheck(t *testing.T) {
	s := subsonictest.New(t, time.Second)
	c, _ := client(t, s.URL, subsonictest.Password)
	at := time.UnixMilli(1700000000123)
	if err := c.Played(ctx, "a-1", at); err != nil {
		t.Fatal(err)
	}
	if got, err := c.LastPlayed(ctx, "a-1"); err != nil || !got.Equal(at) {
		t.Errorf("last played %s %v", got, err)
	}
	if err := c.Check(ctx); err != nil {
		t.Error(err)
	}
	wrong, _ := client(t, s.URL, "wrong")
	if err := wrong.Check(ctx); !errors.Is(err, music.ErrRefused) {
		t.Errorf("wrong password: %v", err)
	}
	s.SetDown(true)
	if err := c.Check(ctx); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("down: %v", err)
	}
}

// An album whose files were replaced is where the server's list has it.
func TestChanged(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 12, 0, 0, 0, time.UTC) }
	s := subsonictest.New(t, time.Second,
		subsonictest.Album{ID: "old", Title: "Old", Created: day(1)},
		subsonictest.Album{ID: "better", Title: "Better", Created: day(2), Changed: day(20)},
		subsonictest.Album{ID: "retagged", Title: "Retagged", Created: day(3), Changed: day(19)},
		subsonictest.Album{ID: "new", Title: "New", Created: day(18)})
	c, _ := client(t, s.URL, subsonictest.Password)
	var as []music.Album
	if err := c.Albums(ctx, func(x []music.Album) { as = x }); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range music.Sort(music.Merge(music.List{Library: "s", Albums: as}, music.List{Library: "f", Albums: []music.Album{{ID: "f", Title: "Folder", Added: day(10)}}}), music.ByChanged) {
		got = append(got, a.Title)
	}
	if want := "[Better Retagged New Folder Old]"; fmt.Sprint(got) != want {
		t.Errorf("%v, want %s", got, want)
	}
}

func TestPlaylists(t *testing.T) {
	s := subsonictest.New(t, time.Second, subsonictest.Album{ID: "a", Title: "A", Artist: "X", Tracks: []string{"One", "Two", "Three"}})
	s.SetPlaylists(subsonictest.Playlist{ID: "p", Name: "Mine", Tracks: []string{"a-1", "gone", "a-2", "a-3"}},
		subsonictest.Playlist{ID: "smart", Name: "Smart", Tracks: []string{"a-1"}, ReadOnly: true})
	c, _ := client(t, s.URL, subsonictest.Password)
	ls, err := c.Playlists(ctx)
	if err != nil || len(ls) != 2 || ls[0].Name != "Mine" || ls[0].Tracks != 4 || ls[0].ReadOnly || !ls[1].ReadOnly {
		t.Fatalf("%+v %v", ls, err)
	}
	is := func(want string) {
		t.Helper()
		if got := fmt.Sprint(s.Playlist("p")); got != want {
			t.Errorf("the server has %s, want %s", got, want)
		}
	}
	ts, err := c.PlaylistTracks(ctx, "p")
	if err != nil || len(ts) != 3 || ts[1].Title != "Two" {
		t.Fatalf("%+v %v", ts, err)
	}
	if err := errors.Join(c.AddToPlaylist(ctx, "p", []string{"a-1"}), c.RenamePlaylist(ctx, "p", "Yours & mine")); err != nil {
		t.Fatal(err)
	}
	is("[Yours & mine a-1 gone a-2 a-3 a-1]")

	// Nothing is lost that the user doesn't know of.
	was := []string{"a-1", "a-2", "a-3", "a-1"}
	if err := c.ReplacePlaylist(ctx, "p", was, was[1:], 0); !errors.Is(err, music.ErrChanged) {
		t.Errorf("lost a track without asking: %v", err)
	}
	if err := c.ReplacePlaylist(ctx, "p", was[1:], was, 1); !errors.Is(err, music.ErrChanged) {
		t.Errorf("replaced another list: %v", err)
	}
	is("[Yours & mine a-1 gone a-2 a-3 a-1]")
	if err := c.ReplacePlaylist(ctx, "p", was, []string{"a-3", "a-1"}, 1); err != nil {
		t.Fatal(err)
	}
	is("[Yours & mine a-3 a-1]")
	if err := c.ReplacePlaylist(ctx, "p", []string{"a-3", "a-1"}, nil, 0); err != nil {
		t.Fatal(err)
	}
	is("[Yours & mine]")

	var long []string
	for range 5000 {
		long = append(long, "a-1")
	}
	if err := c.CreatePlaylist(ctx, "Long", long); err != nil {
		t.Fatal(err)
	}
	if err := c.DeletePlaylist(ctx, "p"); err != nil {
		t.Fatal(err)
	}
	if ls, err := c.Playlists(ctx); err != nil || len(ls) != 2 || ls[1].Name != "Long" || ls[1].Tracks != 5000 {
		t.Errorf("%+v %v", ls, err)
	}
	for _, r := range s.Requests("createPlaylist") {
		if len(r.URL.RawQuery) > 0 {
			t.Error("parameters are in the address")
		}
	}
}

func TestArtistsOfTheSameName(t *testing.T) {
	al := func(id, artist string) subsonictest.Album {
		return subsonictest.Album{ID: id, Title: id, Artist: artist, Tracks: []string{"x"}}
	}
	s := subsonictest.New(t, time.Second, al("1", "R.E.M."), al("2", "R.E.M."), al("3", "REM"))
	c, _ := client(t, s.URL, subsonictest.Password)
	if ids, err := c.ArtistIDs(ctx); err != nil || ids["rem"] != "ar-R.E.M." {
		t.Errorf("%v %v", ids, err)
	}
}

func TestOneFolder(t *testing.T) {
	srv := subsonictest.New(t, time.Second,
		subsonictest.Album{ID: "a", Title: "Kept", Artist: "Aaa", Tracks: []string{"Song"}},
		subsonictest.Album{ID: "b", Title: "Tried", Artist: "Bbb", Tracks: []string{"Song"}, Folder: "New"})
	c, err := subsonic.New("Home", srv.URL, subsonic.NewCredentials(subsonictest.User, subsonictest.Password))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for folder, want := range map[string][]string{"": {"Kept", "Tried"}, "Main": {"Kept"}, "New": {"Tried"}} {
		c := c.In(folder)
		var got []string
		if err := c.Albums(ctx, func(as []music.Album) {
			got = nil
			for _, a := range as {
				got = append(got, a.Title)
			}
		}); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q has %v, %v", folder, got, err)
		}
		found, err1 := c.Search(ctx, "song")
		drawn, err2 := c.Random(ctx, 9)
		ids, err3 := c.ArtistIDs(ctx)
		if err := errors.Join(err1, err2, err3); err != nil || len(found) != len(want) || len(drawn) != len(want) || len(ids) != len(want) {
			t.Errorf("%q: found %v, drew %v, artists %v, %v", folder, found, drawn, ids, err)
		}
	}
	err = c.In("Nwe").Albums(ctx, func([]music.Album) { t.Error("shows albums of other libraries") })
	if err == nil || !strings.Contains(err.Error(), `"Nwe"`) || !strings.Contains(err.Error(), "Main, New") {
		t.Errorf("a wrong name: %v", err)
	}
}

func TestLyrics(t *testing.T) {
	const ok = `{"subsonic-response":{"status":"ok","lyricsList":{"structuredLyrics":[%s]}}}`
	plain := `{"synced":false,"line":[{"value":"Plain"}]}`
	timed := `{"synced":true,"offset":500,"line":[{"start":3000,"value":"B"},{"start":1000,"value":" A "}]}`
	for name, c := range map[string]struct {
		status int
		body   string
		want   string // "-" is none
		fails  bool
	}{
		"none":               {200, fmt.Sprintf(ok, ""), "-", false},
		"empty":              {200, fmt.Sprintf(ok, `{"synced":true,"line":[]}`), "-", false},
		"timed before plain": {200, fmt.Sprintf(ok, plain+","+timed), "500ms A, 2.5s B, ", false},
		"plain":              {200, fmt.Sprintf(ok, plain), "0s Plain, ", false},
		"unknown to server":  {404, "", "-", false},
		"broken":             {200, `{"subsonic-response":`, "", true},
		"server in trouble":  {500, "", "", true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.body)
		}))
		cl, _ := client(t, srv.URL, "x")
		l, err := cl.Lyrics(ctx, music.Track{ID: "1"})
		got := "-"
		if l != nil {
			got = ""
			for _, x := range l.Lines {
				got += fmt.Sprint(x.At, " ", x.Text, ", ")
			}
		}
		if (err != nil) != c.fails || err == nil && got != c.want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if c.status == 404 { // a wrong address is still told as before
			if err := cl.Albums(ctx, func([]music.Album) {}); !errors.Is(err, music.ErrUnreachable) || !strings.Contains(err.Error(), "404") {
				t.Errorf("albums: %v", err)
			}
		}
		srv.Close()
	}
}
