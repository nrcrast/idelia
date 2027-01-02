package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/suggest"
)

// buffer is a bytes.Buffer for several goroutines.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) { b.mu.Lock(); defer b.mu.Unlock(); return b.b.Write(p) }
func (b *buffer) String() string              { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }

// aServer is one with a music server, a ListenBrainz, and a command that keeps
// what is handed over.
type aServer struct {
	t    *testing.T
	dir  string // its data
	srv  *subsonictest.Server
	z    *services
	lb   string
	out  string // what was handed over
	mu   sync.Mutex
	now  time.Time
	web  *httptest.Server
	away atomic.Bool   // it can't be reached
	hour time.Duration // between making lists by itself; short unless it is set
	log  buffer
	plex string // plex.tv's address
}

func (h *aServer) clock() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }

// emptyServer knows no library and nobody.
func emptyServer(t *testing.T, albums ...subsonictest.Album) *aServer {
	t.Helper()
	h := &aServer{t: t, z: &services{}, now: time.Now(), dir: filepath.Join(t.TempDir(), "server"), out: filepath.Join(t.TempDir(), "out")}
	lb := httptest.NewServer(h.z)
	t.Cleanup(lb.Close)
	h.lb = lb.URL
	h.srv = subsonictest.New(t, time.Minute, append(artists("Alpha"), albums...)...)
	return h
}

// newServer runs one that is set up.
func newServer(t *testing.T, albums ...subsonictest.Album) *aServer {
	t.Helper()
	h := emptyServer(t, albums...)
	h.setUp(t)
	h.run(t)
	return h
}

func (h *aServer) setUp(t *testing.T) {
	t.Helper()
	script := h.out + ".sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\n[ -e \"$1.fail\" ] && { echo no room >&2; exit 1; }\ncat > \"$1.new\" && mv \"$1.new\" \"$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, withApart(t, h.srv).ConfigPath)
	c.ListenBrainz, c.Suggestions.HandOver = "me", []string{script, h.out}
	if err := config.Save(filepath.Join(h.dir, "config.yaml"), c); err != nil {
		t.Fatal(err)
	}
}

// run starts it, with an hour that is short.
func (h *aServer) run(t *testing.T) {
	t.Helper()
	if h.hour == 0 {
		h.hour = 200 * time.Millisecond
	}
	s, err := app.NewServer(app.ServeOptions{ListenBrainz: listenbrainz.At(h.lb, h.lb, "test"), Now: h.clock, Out: &h.log, Every: h.hour, PlexAt: h.plex}, h.dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	worked := make(chan struct{})
	go func() { defer close(worked); s.Work(ctx) }()
	handler := s.Handler()
	h.web = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.away.Load() {
			panic(http.ErrAbortHandler)
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		h.web.Close()
		stop()
		<-worked
		if x := h.log.String(); strings.Contains(x, "t=") || strings.Contains(x, "s=") {
			t.Errorf("a login in the log: %s", x)
		}
	})
}

func (h *aServer) handed() (m suggest.Message) {
	b, _ := os.ReadFile(h.out)
	_ = json.Unmarshal(b, &m)
	return m
}

func wants(id, artist, album string) share.Change {
	return share.Change{ID: id, At: time.Now(), Do: share.Wish, Wish: &suggest.Wish{Artist: artist, Album: album}}
}

func (h *aServer) until(t *testing.T, what string, ok func(suggest.Message) bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(h.handed()); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: %+v", what, h.handed())
		}
	}
}

func (h *aServer) code(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := app.Pair(app.ServeOptions{Out: &out}, []string{"--data", h.dir}); err != nil {
		t.Fatal(err)
	}
	code, _, _ := strings.Cut(out.String(), "\n")
	return code
}

// access pairs a computer.
func (h *aServer) access(t *testing.T) config.Server {
	t.Helper()
	c, err := api.At(h.web.URL, "")
	if err == nil {
		err = c.Pair(context.Background(), h.code(t), "computer")
	}
	if err != nil {
		t.Fatal(err)
	}
	return config.Server{URL: c.Address(), Key: c.Key()}
}

func (h *aServer) client(t *testing.T) *api.Client {
	t.Helper()
	a := h.access(t)
	c, err := api.At(a.URL, a.Key)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// many devices at once lose nothing.
func TestServerSyncs(t *testing.T) {
	t.Parallel()
	h := newServer(t)
	c := h.client(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			id := string(rune('a' + i))
			a, err := c.Sync(ctx, share.Request{Version: 1, Changes: []share.Change{wants(id, "Artist "+id, "B")}})
			if err != nil || len(a.Done) != 1 || a.Done[0] != id {
				t.Errorf("%v %v", err, a.Done)
			}
		})
	}
	wg.Wait()
	if a, err := c.Sync(ctx, share.Request{Version: 1}); err != nil || len(a.Shared.Reactions.Wishes) != 20 {
		t.Errorf("%v %d", err, len(a.Shared.Reactions.Wishes))
	}
	if _, err := c.Sync(ctx, share.Request{Version: 9}); err == nil || !strings.Contains(err.Error(), "update the idelia server") {
		t.Error(err)
	}
	if _, err := c.Sync(ctx, share.Request{}); err == nil {
		t.Error("no version")
	}
}

func TestServerSetup(t *testing.T) {
	t.Parallel()
	h := emptyServer(t)
	h.run(t)
	c := h.client(t)
	ctx := context.Background()
	own, err := config.Load(withServer(t, h.srv).ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	l := api.Of(own.Libraries[0])
	bad := l
	bad.Token = "wrong"
	if err := c.SetLibrary(ctx, bad); err == nil || strings.Contains(err.Error(), "wrong") && strings.Contains(err.Error(), "t=") {
		t.Error(err)
	}
	if s, _ := c.Setup(ctx); len(s.Libraries) != 0 {
		t.Error("it kept a wrong login")
	}
	if err := c.SetLibrary(ctx, l); err != nil {
		t.Fatal(err)
	}
	s, err := c.Setup(ctx)
	if err != nil || len(s.Libraries) != 1 || s.Libraries[0].URL != l.URL || s.Libraries[0].Salt+s.Libraries[0].Token != "" {
		t.Errorf("%v %+v", err, s)
	}

	// Its login isn't sent anywhere else.
	var got []string
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = append(got, r.URL.String()) }))
	defer thief.Close()
	for _, x := range []api.Library{{Name: l.Name, User: l.User, URL: thief.URL}, {Name: l.Name, URL: thief.URL}, {Name: "Other", User: l.User, URL: l.URL}, {Name: l.Name, User: "root", URL: l.URL}} {
		if err := c.SetLibrary(ctx, x); err == nil || !strings.Contains(err.Error(), "login") {
			t.Errorf("%+v: %v", x, err)
		}
	}
	if len(got) > 0 {
		t.Errorf("sent %v", got)
	}
	same := s.Libraries[0]
	same.Apart = true
	if err := c.SetLibrary(ctx, same); err != nil {
		t.Error("without a login, at the same address: ", err)
	}
	if err := c.SetUser(ctx, " "); err == nil {
		t.Error("no name")
	}
	if i, err := os.Stat(filepath.Join(h.dir, "config.yaml")); err != nil || i.Mode().Perm() != 0o600 {
		t.Error("others may read the login")
	}
}

var aCode = regexp.MustCompile(`[A-Z2-9]{4}-[A-Z2-9]{4}`)

// toServer opens the row of the server in the settings.
func (s *screen) toServer() {
	s.press("s")
	s.sees("idelia server  ")
	for range 9 {
		s.press("down")
	}
	s.press("enter")
}

func alone(t *testing.T, h *aServer, wishes string) app.Options {
	t.Helper()
	o := withServer(t, h.srv)
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	c.ListenBrainz = "me"
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	o.QueuePath = filepath.Join(t.TempDir(), "queue.json")
	o.CheckEvery = 100 * time.Millisecond
	o.ListenBrainz = listenbrainz.At(h.lb, h.lb, "test")
	if err := os.WriteFile(beside(o, "reactions.json"), []byte(`{"Wishes":[`+wishes+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return o
}

// All of it from the settings: pair, see the lists, let another one in, take
// its access away, and leave.
func TestPairInSettings(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.run(t)
	one, two := alone(t, h, `{"Artist":"Old One","Album":"Debut"}`), alone(t, h, `{"Artist":"Old Two","Album":"Debut"}`)
	s := startHome(t, 150, 50, one)
	s.toServer()
	s.sees("Address:")
	s.paste(h.web.URL)
	s.press("enter")
	s.sees("Code:", "ListenBrainz name.")
	s.paste("AAAA-AAAA")
	s.press("enter")
	s.sees("Not paired: this code isn't valid")
	s.press("enter")
	s.sees("Address:")
	s.paste(h.web.URL)
	s.press("enter")
	s.sees("Code:")
	s.paste(h.code(t))
	s.press("enter")
	s.sees("idelia server", h.web.URL)
	saved(t, one.ConfigPath, func(c config.Config) bool { return c.Server.Key != "" && c.ListenBrainz == "me" })
	kept(t, filepath.Join(h.dir, "shared.json"), "Old One")
	kept(t, filepath.Join(h.dir, "config.yaml"), "listenbrainz: me")
	s.press("esc", "7")
	s.sees("Wishlist", "Old One", "This week", "Newcomer 0")

	// It lets another one in.
	s.toServer()
	s.sees("Pair another device", "Uses ", "ListenBrainz user name", "this one")
	s.press("enter")
	s.sees("works once, until")
	code := aCode.FindString(s.now())
	s2 := startHome(t, 150, 50, two)
	s2.toServer()
	s2.sees("Address:")
	s2.paste(h.web.URL)
	s2.press("enter")
	s2.sees("Code:")
	s2.paste(code)
	s2.press("enter")
	s2.sees("idelia server", h.web.URL)
	s2.press("esc", "7")
	s2.sees("Old One", "Old Two")
	s.press("esc", "esc", "7")
	s.sees("Old Two")

	// And takes that back.
	c, err := config.Load(two.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := api.At(c.Server.URL, c.Server.Key)
	s.toServer()
	s.sees("Stop using the server")
	s.press("G", "up", "enter")
	s.sees("Remove its access")
	s.press("down", "enter")
	s.sees("has no access any more")
	if _, err := x.Devices(context.Background()); err != api.ErrKey {
		t.Fatal("the key still works: ", err)
	}
	s.press("esc")
	time.Sleep(2 * time.Second) // it may find out by itself, and other messages come after that
	s2.press("7", "g", "w")
	s2.sees("no access to the idelia server")
	s2.toServer()
	s2.sees("Pair this device again", "Stop using the server")
	s2.press("down", "enter")
	s2.sees("Stop using the idelia server?")
	s2.press("down", "enter")
	s2.sees("Not connected")
	s2.press("esc", "7")
	s2.sees("Old One", "Old Two")
	saved(t, two.ConfigPath, func(c config.Config) bool { return c.Server == config.Server{} })
	kept(t, beside(two, "reactions.json"), "Old One")
	if _, err := os.Stat(beside(two, "shared.json")); err == nil {
		t.Error("the copy is still there")
	}

	// Another address of the music, from whatever device, isn't where the login
	// goes without being typed.
	was, _ := config.Load(one.ConfigPath)
	x, _ = api.At(was.Server.URL, was.Server.Key)
	l := api.Of(was.Libraries[0])
	l.URL = strings.Replace(l.URL, "127.0.0.1", "localhost", 1)
	if err := x.SetLibrary(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	s.toServer()
	s.sees(l.URL)
	s.press("down", "down", "enter")
	s.sees("Type the address that the", "Address: "+was.Libraries[0].URL)
	s.press("esc", "esc")

	// The first leaves, and its key ends.
	s.toServer()
	s.sees("Stop using the server")
	s.press("G", "enter")
	s.sees("Stop using the idelia server?")
	s.press("down", "enter")
	s.sees("Not connected")
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := x.Devices(context.Background()); err == api.ErrKey {
			break
		} else if time.Now().After(end) {
			t.Fatal("the key still works: ", err)
		}
	}
}

// A server that lost its data gets it from the devices.
func TestAnotherServer(t *testing.T) {
	t.Parallel()
	needMPV(t)
	old := newServer(t)
	if _, err := old.client(t).Sync(context.Background(), share.Request{Version: 1, Changes: []share.Change{wants("a", "Wanted", "Debut"), wants("b", "Off", "Debut")}}); err != nil {
		t.Fatal(err)
	}
	o := old.computer(t)
	s := startHome(t, 150, 40, o)
	s.press("7")
	s.sees("Wanted", "Newcomer 0")
	s.quit()

	next := newServer(t)
	// There, one was taken off already.
	x := wants("c", "Off", "Debut")
	x.Do = share.Unwish
	if _, err := next.client(t).Sync(context.Background(), share.Request{Version: 1, Changes: []share.Change{x}}); err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, o.ConfigPath)
	c.Server = next.access(t)
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	s = startHome(t, 150, 40, o)
	kept(t, filepath.Join(next.dir, "shared.json"), "Wanted")
	s.press("7")
	s.sees("Wanted")
	s.loses("Off")
}

func TestServerWorksAlone(t *testing.T) {
	t.Parallel()
	h := newServer(t, subsonictest.Album{ID: "va", Title: "Many", Artist: "Various Artists", By: "Newcomer 1", Tracks: []string{"Hit 1"}})
	h.until(t, "a list without a device", func(m suggest.Message) bool {
		return len(m.Tracks) > 0 && !slices.ContainsFunc(m.Tracks, func(s suggest.Song) bool { return s.Title == "Hit 1" })
	})
	c := h.client(t)
	sync := func(cs ...share.Change) share.Reply {
		t.Helper()
		a, err := c.Sync(context.Background(), share.Request{Version: 1, Changes: cs})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	until := func(what string, ok func(share.Reply) bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(sync()); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: %+v", what, sync())
			}
		}
	}
	// A wish for something owned comes true.
	sync(wants("a", "Alpha", "Alpha album 1"), wants("b", "Beta", "Debut"))
	until("the wish", func(a share.Reply) bool {
		return len(a.Shared.Reactions.Wishes) == 1 && a.Shared.Reactions.Wishes[0].Artist == "Beta" && a.Trouble == ""
	})
	monday := sync().Lists.Monday

	// A week later. While something is down, the old list stays.
	h.srv.SetDown(true)
	h.mu.Lock()
	h.now = h.now.AddDate(0, 0, 7)
	h.mu.Unlock()
	until("no trouble", func(a share.Reply) bool {
		return a.Lists.Monday.Equal(monday) && strings.Contains(a.Trouble, "no new lists") && !strings.Contains(a.Trouble, "t=")
	})
	h.srv.SetDown(false)
	next := monday.AddDate(0, 0, 7)
	until("the next week", func(a share.Reply) bool { return a.Lists.Monday.Equal(next) && a.Trouble == "" })
	h.until(t, "handing it over", func(m suggest.Message) bool { return m.Week == next.Format(time.DateOnly) })

	// What can't be handed over is told, and comes later.
	if err := os.WriteFile(h.out+".fail", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	sync(wants("c", "Carol", "Debut"))
	until("no word of it", func(a share.Reply) bool { return strings.Contains(a.Trouble, "no room") })
	os.Remove(h.out + ".fail")
	h.until(t, "Carol", func(m suggest.Message) bool { return len(m.Wishes) == 2 })

	if a := sync(share.Change{ID: "odd", Do: "dance"}); !slices.Equal(a.Unknown, []string{"odd"}) || len(a.Done) != 0 {
		t.Errorf("%+v", a)
	}
	// A damaged file isn't replaced.
	if err := os.WriteFile(filepath.Join(h.dir, "shared.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Sync(context.Background(), share.Request{Version: 1}); err == nil || !strings.Contains(err.Error(), "can't be read") {
		t.Error(err)
	}
}

// The lists of a device that joins count, so that no song comes twice.
func TestServerTakesWeeksOver(t *testing.T) {
	t.Parallel()
	h := emptyServer(t)
	h.run(t)
	c := h.client(t)
	last := suggest.Monday(h.now).AddDate(0, 0, -7*9).Format(time.DateOnly)
	if _, err := c.Sync(context.Background(), share.Request{Version: 1, Weeks: []suggest.Week{{Monday: last, Tracks: []suggest.Track{{Title: "Hit 0", Artist: "Newcomer 0"}}}}}); err != nil {
		t.Fatal(err)
	}
	h.setUp(t)
	h.until(t, "a list", func(m suggest.Message) bool { return len(m.Tracks) > 0 })
	if slices.ContainsFunc(h.handed().Tracks, func(s suggest.Song) bool { return s.Title == "Hit 0" }) {
		t.Error("Hit 0 again")
	}
}

func mustLoad(t *testing.T, path string) config.Config {
	t.Helper()
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The server may need another address for the music than the computer has.
func TestAddressForServer(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.run(t)
	o := alone(t, h, "")
	s := startHome(t, 150, 50, o)
	s.sees("● Far")
	h.srv.SetDown(true)
	s.toServer()
	s.sees("Address:")
	s.paste(h.web.URL)
	s.press("enter")
	s.sees("Code:")
	s.paste(h.code(t))
	s.press("enter")
	s.sees("Paired, but the idelia server can't use " + h.srv.URL)
	h.srv.SetDown(false)
	s.press("enter")
	s.sees("Let it use Far")
	s.press("down", "down", "enter")
	s.sees("Type the address that the")
	s.press("enter")
	s.sees("The idelia server uses Far")
	kept(t, filepath.Join(h.dir, "config.yaml"), "name: Far")
}
