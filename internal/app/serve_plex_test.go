package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/plextest"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/ui"
)

// plexServer runs an idelia server that knows no library, beside a Plex server.
func plexServer(t *testing.T, albums ...plextest.Album) (*aServer, *plextest.Server) {
	t.Helper()
	srv := plextest.New(t, time.Minute, albums...)
	h := emptyServer(t)
	h.plex = srv.URL
	h.run(t)
	return h, srv
}

// intoPlex lets the idelia server into Plex, from a paired device.
func intoPlex(t *testing.T, c *api.Client, srv *plextest.Server) api.Library {
	t.Helper()
	ctx := context.Background()
	x, err := c.PlexBegin(ctx)
	if err != nil || x.Code != plextest.Code {
		t.Fatal(x, err)
	}
	srv.Type()
	f, err := c.PlexLook(ctx)
	if err != nil || !f.Typed || len(f.Places) == 0 {
		t.Fatalf("%+v %v", f, err)
	}
	l, err := c.PlexTake(ctx, f.Places[0])
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// secretsOf returns what nobody may see: the server's key for Plex, and every access
// that it keeps.
func secretsOf(t *testing.T, h *aServer) []string {
	t.Helper()
	l := mustLoad(t, filepath.Join(h.dir, "config.yaml")).Libraries[0]
	out := []string{l.Key, l.Device}
	files, _ := filepath.Glob(filepath.Join(h.dir, "cache", "plex", "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if i, _ := os.Stat(f); i.Mode().Perm() != 0o600 {
			t.Errorf("others may read %s", f)
		}
		_, rest, _ := strings.Cut(string(b), `"token":"`)
		token, _, _ := strings.Cut(rest, `"`)
		out = append(out, token)
	}
	if len(out) < 3 || slices.Contains(out, "") {
		t.Fatalf("there are %d secrets, or an empty one", len(out))
	}
	return out
}

// Everything that a page can ask for comes from Plex, and the access stays on the
// server.
func TestServerPlaysFromPlex(t *testing.T) {
	t.Parallel()
	a := plexAlbum("", "Harbour", "Ann", "One", "Two", "Three")
	a.Genres, a.Cover = []string{"Folk"}, []byte("\x89PNG\r\n\x1a\n picture")
	a.Lyrics = []subsonictest.Line{{At: 0, Text: "Begin"}, {At: 5 * time.Second, Text: "End"}}
	h, srv := plexServer(t, a, plexAlbum("", "Lanterns", "Bo", "Four"))
	srv.SetPlaylists(plextest.Playlist{ID: "77", Name: "Mine", Tracks: []string{"1001", "1002", "1003"}}, plextest.Playlist{ID: "78", Name: "Rules", Smart: true, Tracks: []string{"1002"}})
	srv.SetSimilar("Ann", "Bo")
	ctx := context.Background()
	one := h.client(t)
	l := intoPlex(t, one, srv)
	if l.Name != "Attic" || l.Kind != api.KindPlex {
		t.Errorf("%+v", l)
	}
	lib := ui.Through(config.Server{URL: one.Address(), Key: one.Key()}, []api.Library{l})[0]
	c, err := subsonic.New(lib.Name, lib.URL, subsonic.Credentials{User: lib.User, Salt: lib.Salt, Token: lib.Token})
	if err != nil {
		t.Fatal(err)
	}
	if kind, err := c.Ping(ctx); err != nil || kind != "plex" {
		t.Error(kind, err)
	}
	var as []music.Album
	if err := c.Albums(ctx, func(p []music.Album) { as = p }); err != nil || len(as) != 2 {
		t.Fatal(as, err)
	}
	if x := as[0]; x.Title != "Harbour" || x.Artist != "Ann" || x.Year != 2001 || x.Tracks != 3 || !slices.Equal(x.Genres, []string{"Folk"}) {
		t.Errorf("%+v", x)
	}
	ts, err := c.Tracks(ctx, as[0].ID)
	if err != nil || len(ts) != 3 || ts[1].Title != "Two" || ts[1].Number != 2 || ts[0].AlbumID != as[0].ID || ts[0].Length != time.Minute || ts[0].Format == "" {
		t.Fatalf("%+v %v", ts, err)
	}
	if b, err := c.Cover(ctx, ts[0]); err != nil || !bytes.Equal(b, a.Cover) {
		t.Errorf("the cover: %q %v", b, err)
	}
	if found, err := c.Search(ctx, "four"); err != nil || len(found) != 1 || found[0].Title != "Four" {
		t.Errorf("%+v %v", found, err)
	}
	if r, err := c.Random(ctx, 3); err != nil || len(r) != 3 {
		t.Errorf("%+v %v", r, err)
	}
	ids, err := c.ArtistIDs(ctx)
	if err != nil || len(ids) != 2 {
		t.Errorf("%v %v", ids, err)
	}
	if like, err := c.SimilarArtists(ctx, ids["ann"]); err != nil || !slices.Equal(like, []string{"Bo"}) {
		t.Errorf("%v %v", like, err)
	}
	if w, err := c.Lyrics(ctx, ts[0]); err != nil || w == nil || !w.Timed || len(w.Lines) != 2 || w.Lines[1].At != 5*time.Second {
		t.Errorf("%+v %v", w, err)
	}
	if err := errors.Join(c.Playing(ctx, ts[0].ID), c.Played(ctx, ts[0].ID, time.Now())); err != nil || srv.Count(ts[0].ID) != 1 {
		t.Errorf("%d plays, %v", srv.Count(ts[0].ID), err)
	}
	if at, err := c.LastPlayed(ctx, ts[0].ID); err != nil || time.Since(at) > time.Minute {
		t.Errorf("%v %v", at, err)
	}

	// Playlists.
	ps, err := c.Playlists(ctx)
	if err != nil || len(ps) != 2 || ps[0].Name != "Mine" || ps[0].Tracks != 3 || ps[0].ReadOnly || !ps[1].ReadOnly {
		t.Fatalf("%+v %v", ps, err)
	}
	is := func(id string, want ...string) {
		t.Helper()
		if err != nil || !slices.Equal(srv.Playlist(id), want) {
			t.Errorf("%q, want %q; %v", srv.Playlist(id), want, err)
		}
	}
	err = c.ReplacePlaylist(ctx, "77", []string{"1001", "1002", "1003"}, []string{"1003", "1001"}, 0)
	is("77", "Mine", "1003", "1001")
	err = c.ReplacePlaylist(ctx, "77", []string{"1001"}, []string{"1003"}, 0)
	if !errors.Is(err, music.ErrChanged) {
		t.Errorf("it was changed meanwhile: %v", err)
	}
	err = errors.Join(c.AddToPlaylist(ctx, "77", []string{"2001"}), c.RenamePlaylist(ctx, "77", "Ours"))
	is("77", "Ours", "1003", "1001", "2001")
	err = c.ReplacePlaylist(ctx, "77", []string{"1003", "1001", "2001"}, nil, 0)
	is("77", "Ours")
	err = c.CreatePlaylist(ctx, "New", []string{"1002"})
	is("New", "New", "1002")
	if err = c.DeletePlaylist(ctx, "77"); err != nil {
		t.Error(err)
	}
	if ps, _ := c.Playlists(ctx); len(ps) != 2 {
		t.Errorf("not deleted: %+v", ps)
	}
	if last, err := c.LastScan(ctx); err != nil || last == "" {
		t.Errorf("%q %v", last, err)
	}
	if err := c.Scan(ctx); err != nil {
		t.Error(err)
	}

	// A part of a file, and nothing that tells where it is from.
	src, err := c.Source(ts[0])
	if err != nil {
		t.Fatal(err)
	}
	secret := append(secretsOf(t, h), srv.URL)
	tells := func(what, text string) {
		t.Helper()
		for _, x := range secret {
			if strings.Contains(text, x) {
				t.Errorf("%s has a secret or Plex's address in it", what)
			}
		}
	}
	get := func(address, part string) (*http.Response, string) {
		r, _ := http.NewRequest(http.MethodGet, address, nil)
		if part != "" {
			r.Header.Set("Range", part)
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		b, _ := io.ReadAll(a.Body)
		return a, string(b)
	}
	whole, all := get(src, "")
	r, part := get(src, "bytes=10-29")
	if whole.StatusCode != http.StatusOK || r.StatusCode != http.StatusPartialContent || part != all[10:30] || !strings.HasPrefix(r.Header.Get("Content-Range"), "bytes 10-29/") {
		t.Errorf("a part: %d %v", r.StatusCode, r.Header)
	}
	for name, v := range r.Header {
		tells("a header "+name, strings.Join(v, " "))
	}
	id := "id=" + ts[0].ID
	for what, address := range map[string]string{
		"another path of Plex": strings.Replace(src, id, "id=1001%2F..%2F..%2F..%2Fidentity", 1),
		"no track":             strings.Replace(src, id, "id=99999", 1),
		"another picture":      strings.Replace(strings.Replace(src, id, "id=http%3A%2F%2F127.0.0.1%3A1%2Fx", 1), "stream", "getCoverArt", 1),
		"another call":         strings.Replace(src, "stream", "deleteUser", 1),
	} {
		a, b := get(address, "")
		if a.StatusCode/100 != 4 {
			t.Errorf("%s: %d %s", what, a.StatusCode, b)
		}
		tells(what, b)
	}

	// Plex takes the access back, or is away.
	srv.SetDown(true)
	if err := c.Check(ctx); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("away: %v", err)
	}
	_, b := get(src, "")
	tells("a track while it is away", b)
	srv.SetDown(false)
	srv.Forget()
	if _, err := c.Tracks(ctx, as[1].ID); err == nil || !strings.Contains(err.Error(), "Plex") {
		t.Errorf("refused: %v", err)
	} else {
		tells("an error", err.Error())
	}

	// The settings of a device don't have it either.
	for _, path := range []string{"setup", "devices", "setup/plex"} {
		r, _ := http.NewRequest(http.MethodGet, one.Address()+"/api/"+path, nil)
		r.Header.Set("Authorization", "Bearer "+one.Key())
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(a.Body)
		a.Body.Close()
		for _, x := range secret[:len(secret)-1] { // the address isn't secret here
			if strings.Contains(string(b), x) {
				t.Errorf("%s has a secret in it", path)
			}
		}
	}
	tells("the log", h.log.String())
}

// Who can let the server into Plex, and where its access goes.
func TestServerSignsInToPlex(t *testing.T) {
	t.Parallel()
	h, srv := plexServer(t, plexAlbum("", "Harbour", "Ann", "One"), plexAlbum("Tidy", "Lanterns", "Bo", "Two"))
	ctx := context.Background()
	one, two := h.client(t), h.client(t)
	nobody, _ := api.At(h.web.URL, "")
	if _, err := nobody.PlexBegin(ctx); !errors.Is(err, api.ErrKey) {
		t.Errorf("without a key: %v", err)
	}
	plugin, _ := api.At(h.web.URL, h.pluginKey(t))
	if _, err := plugin.PlexBegin(ctx); err == nil {
		t.Error("a plugin may sign in")
	}
	if f, err := one.PlexLook(ctx); err != nil || f.Error == "" {
		t.Error("nothing has begun")
	}
	if !nobody.Entry(ctx).Login {
		t.Error("a server without a library takes logins, as it says why they don't work")
	}
	if _, err := one.PlexBegin(ctx); err != nil {
		t.Fatal(err)
	}
	if f, err := one.PlexLook(ctx); err != nil || f.Typed {
		t.Errorf("%+v %v", f, err)
	}
	srv.Type()
	if f, err := two.PlexLook(ctx); err != nil || f.Typed || !strings.Contains(f.Error, "another device") {
		t.Errorf("another device goes on: %+v %v", f, err)
	}
	f, err := one.PlexLook(ctx)
	if err != nil || len(f.Places) != 3 {
		t.Fatalf("%+v %v", f, err)
	}
	bad := f.Places[0]
	bad.Address = "http://127.0.0.1:1"
	if _, err := one.PlexTake(ctx, bad); err == nil {
		t.Error("an address that wasn't found")
	}
	if _, err := two.PlexTake(ctx, f.Places[0]); err == nil {
		t.Error("another device took it")
	}
	tidy := f.Places[slices.IndexFunc(f.Places, func(p plex.Place) bool { return p.Folder == "Tidy" })]
	l, err := one.PlexTake(ctx, tidy)
	if err != nil || l.Name != "Tidy" {
		t.Fatalf("%+v %v", l, err)
	}
	if nobody.Entry(ctx).Login {
		t.Error("a login can't work")
	}
	if err := nobody.SignIn(ctx, "me", "x", "x"); err == nil || !strings.Contains(err.Error(), "Use a code") {
		t.Error(err)
	}

	// Its address can't be changed from outside.
	l.URL = "http://127.0.0.1:1"
	if err := one.SetLibrary(ctx, l); err == nil {
		t.Error("the access would go elsewhere")
	}
	l.User, l.Salt, l.Token = subsonictest.User, "a", "b"
	l.URL = h.srv.URL
	if err := one.SetLibrary(ctx, l); err == nil {
		t.Error("a login takes the place of the Plex library")
	}

	// Signing in again takes the place of the library, and the old access goes.
	before := mustLoad(t, filepath.Join(h.dir, "config.yaml")).Libraries[0]
	old, _ := filepath.Glob(filepath.Join(h.dir, "cache", "plex", "*.json"))
	if _, err := two.PlexBegin(ctx); err != nil {
		t.Fatal(err)
	}
	srv.Type()
	if _, err := two.PlexLook(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := two.PlexTake(ctx, tidy); err != nil {
		t.Fatal(err)
	}
	ls := mustLoad(t, filepath.Join(h.dir, "config.yaml")).Libraries
	if len(ls) != 1 || ls[0].Name != "Tidy" || ls[0].Key == before.Key || ls[0].Device == before.Device {
		t.Errorf("there are %d libraries, or the key is the old one", len(ls))
	}
	for _, f := range old {
		if _, err := os.Stat(f); err == nil {
			t.Error("the old access is still there")
		}
	}
}

// The first device of a server that will play from Plex can be a browser.
func TestPageSetsUpPlex(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h, srv := plexServer(t, plexAlbum("", "Harbour", "Ann", "First", "Second"))
	browser, tab := &memory{}, &memory{}
	s := openPage(t, page.Kept{Tab: tab, Browser: browser}, h.web.URL)
	s.withCode(h.code(t))
	s.sees("User name", "Plex")
	s.press("up", "right")
	s.sees("● Plex", "gets its own access")
	s.press("enter", "enter")
	s.sees("A B 1 2", "plex.tv/link")
	srv.Type()
	s.sees("1 Home")
	s.press("2")
	s.sees("Harbour", "First")
	s.press("enter")
	s.sees("Playing · 1 of 2")
	s.runs(1)
	for _, x := range append(secretsOf(t, h), srv.URL) {
		if tab.has(x) || browser.has(x) {
			t.Error("the browser has the access, the key or Plex's address")
		}
	}

	// Signing in again doesn't add it twice.
	s.toServer()
	s.sees("Uses Attic", "on Plex")
	s.press("down", "down", "enter")
	s.sees("● Plex", "Get a code")
	s.press("enter")
	s.sees("A B 1 2")
	srv.Type()
	s.sees("The idelia server uses Attic")
	s.press("2")
	s.sees("Harbour", "First", "1 album")
	s.quit()
	if c, _ := (page.Kept{Tab: tab, Browser: browser}).Config(); len(c.Libraries) != 1 {
		t.Errorf("the page has %d libraries", len(c.Libraries))
	}

	// Another tab is asked for a code at once.
	s = openPage(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL)
	s.sees("● Code", "ABCD-EFGH")
	s.paste(h.code(t))
	s.press("enter")
	s.sees("1 Home")
	s.press("2")
	s.sees("Harbour")
}

// From a terminal, only the idelia server gets in.
func TestServerPlexFromTerminal(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h, srv := plexServer(t, plexAlbum("", "Harbour", "Ann", "First"))
	o := withServer(t, h.srv)
	c := mustLoad(t, o.ConfigPath)
	c.Server = h.access(t)
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	opened := make(chan string, 1)
	o.OpenLink = func(at string) error { opened <- at; return nil }
	s := startHome(t, 130, 44, o)
	s.toServer()
	s.sees("Let it use Plex")
	s.press("down", "down", "down", "enter")
	s.sees("Let the idelia server play from Plex", "Get a code")
	s.press("enter")
	s.sees("A B 1 2")
	if at := <-opened; at != plex.Link {
		t.Errorf("opened %q", at)
	}
	srv.Type()
	s.sees("The idelia server uses Attic")
	if ls := mustLoad(t, filepath.Join(h.dir, "config.yaml")).Libraries; len(ls) != 1 || ls[0].Type != config.TypePlex {
		t.Errorf("the server has %d libraries", len(ls))
	}
	if ls := mustLoad(t, o.ConfigPath).Libraries; len(ls) != 1 || ls[0].Type == config.TypePlex {
		t.Errorf("this device has %d libraries", len(ls))
	}
}

// A server that plays from Plex makes the lists, and plugins get them and the wishes.
func TestPlexListsAndPlugins(t *testing.T) {
	t.Parallel()
	var as []plextest.Album
	for _, a := range artists("Alpha", "Beta") {
		as = append(as, plextest.Album{Album: a})
	}
	h, srv := plexServer(t, as...)
	ctx := context.Background()
	c, plugin := h.client(t), h.pluginKey(t)
	intoPlex(t, c, srv)
	if err := c.SetUser(ctx, "me"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Sync(ctx, share.Request{Version: share.Version, Changes: []share.Change{wants("a", "Somebody", "Elsewhere"), wants("b", "Alpha", as[0].Title)}}); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		a, err := c.Sync(ctx, share.Request{Version: share.Version})
		if w := a.Shared.Reactions.Wishes; err == nil && a.Lists != nil && len(a.Lists.Week) > 0 && len(w) == 1 && w[0].Artist == "Somebody" && a.Trouble == "" {
			break // the other one is on Plex
		}
		if time.Now().After(end) {
			t.Fatalf("%+v %v", a, err)
		}
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		r, _ := http.NewRequest(http.MethodGet, h.web.URL+"/api/wanted", nil)
		r.Header.Set("Authorization", "Bearer "+plugin)
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(a.Body)
		a.Body.Close()
		if strings.Contains(string(b), "Somebody") && strings.Contains(string(b), "Hit ") {
			for _, x := range append(secretsOf(t, h), srv.URL) {
				if strings.Contains(string(b), x) {
					t.Error("a plugin gets a secret, or Plex's address")
				}
			}
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%d %s", a.StatusCode, b)
		}
	}
}

// pluginKey returns the key of a paired plugin.
func (h *aServer) pluginKey(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	x, err := h.client(t).NewCode(ctx, api.For{Plugin: true})
	if err != nil {
		t.Fatal(err)
	}
	a, err := http.Post(h.web.URL+"/api/pair", "application/json", strings.NewReader(`{"code":"`+x.Code+`","name":"fetcher","may":["wanted"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Body.Close()
	var j api.Joined
	if err := json.NewDecoder(a.Body).Decode(&j); err != nil || j.Key == "" {
		t.Fatal("not paired: ", a.Status, err)
	}
	return j.Key
}
