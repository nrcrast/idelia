package server_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/suggest"
)

// keeper is one that notes what it is asked to do.
type keeper struct {
	mu   sync.Mutex
	jobs []server.Job
	hold chan struct{} // Do waits for it, if set
	due  server.Job
	lib  config.Library

	wanted  api.Wanted
	fetched map[string][]suggest.Fetched
}

func (k *keeper) SignIn(_ context.Context, l api.Login) error {
	x := l.Subsonic
	sum := md5.Sum([]byte("right" + x.Salt))
	switch {
	case x.User == "away":
		return errors.New("can't reach it")
	case x.User != "me" || x.Token != hex.EncodeToString(sum[:]):
		return subsonic.ErrRefused
	}
	return nil
}
func (k *keeper) Wanted() (api.Wanted, error) { k.mu.Lock(); defer k.mu.Unlock(); return k.wanted, nil }
func (k *keeper) want(tag string)             { k.mu.Lock(); defer k.mu.Unlock(); k.wanted.Tag = tag }
func (k *keeper) Fetched(_ context.Context, id string, fs []suggest.Fetched) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fetched == nil {
		k.fetched = map[string][]suggest.Fetched{}
	}
	k.fetched[id] = fs
	return nil
}

func (k *keeper) Sync(context.Context, share.Request) (share.Reply, server.Job, error) {
	return share.Reply{Version: 1}, k.due, nil
}
func (k *keeper) Do(ctx context.Context, j server.Job) (string, error) {
	k.mu.Lock()
	k.jobs = append(k.jobs, j)
	k.mu.Unlock()
	if k.hold != nil {
		select {
		case <-k.hold:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "done", nil
}
func (k *keeper) count() int                                    { k.mu.Lock(); defer k.mu.Unlock(); return len(k.jobs) }
func (k *keeper) Setup() (api.Setup, error)                     { return api.Setup{}, nil }
func (k *keeper) SetLibrary(context.Context, api.Library) error { return nil }
func (k *keeper) Library(name string) (config.Library, error) {
	if name != "Beets" {
		return config.Library{}, errors.New("no such library")
	}
	return k.lib, nil
}
func (k *keeper) Similar(_ context.Context, id string) ([]string, error) {
	return []string{"like " + id}, nil
}
func (k *keeper) Open(config.Library) (server.Whole, error) { return nil, errors.New("no") }
func (k *keeper) Entry() api.Entry                          { return api.Entry{Login: true} }
func (k *keeper) PlexBegin(context.Context, string) (api.PlexCode, error) {
	return api.PlexCode{}, nil
}
func (k *keeper) PlexLook(context.Context, string) (api.PlexFound, error) {
	return api.PlexFound{}, nil
}
func (k *keeper) PlexAt(context.Context, string, string) (api.PlexFound, error) {
	return api.PlexFound{}, nil
}
func (k *keeper) PlexTake(context.Context, string, plex.Place) (api.Library, error) {
	return api.Library{}, nil
}
func (k *keeper) SetUser(context.Context, string) error { return errors.New("no such user") }

type home struct {
	t   *testing.T
	dir string
	url string
	s   *server.Server
	k   *keeper
	log *bytes.Buffer
	mu  sync.Mutex
	now time.Time
}

func (h *home) clock() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }
func (h *home) later(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = h.now.Add(d)
}

func newHome(t *testing.T) *home {
	t.Helper()
	h := &home{t: t, dir: t.TempDir(), k: &keeper{}, log: &bytes.Buffer{}, now: time.Now()}
	h.start()
	return h
}

func (h *home) start() {
	h.t.Helper()
	s, err := server.New(server.Options{Dir: h.dir, Keeper: h.k, Log: h.log, Now: h.clock})
	if err != nil {
		h.t.Fatal(err)
	}
	x := httptest.NewServer(s.Handler())
	h.t.Cleanup(x.Close)
	h.s, h.url = s, x.URL
}

func (h *home) code() string {
	h.t.Helper()
	c, err := server.NewCode(h.dir, h.clock(), false)
	if err != nil {
		h.t.Fatal(err)
	}
	return c.Code
}

func (h *home) at(key string) *api.Client {
	h.t.Helper()
	c, err := api.At(h.url, key)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

func (h *home) pair(name string) *api.Client {
	h.t.Helper()
	c := h.at("")
	if err := c.Pair(context.Background(), h.code(), name); err != nil {
		h.t.Fatal(err)
	}
	return c
}

func TestAddressKeepsItsPath(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"http://x/a%2523", "http://x/a%253F", "http://x/a%23", "http://x/a%3Fb"} {
		clean, err := subsonic.CleanAddress(typed) // as when it is set up
		if err != nil {
			t.Fatal(err)
		}
		c, err := subsonic.New("x", clean, subsonic.Credentials{})
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.Request(context.Background(), "GET", "ping", nil)
		if err != nil || !strings.HasSuffix(r.URL.Path, "/rest/ping.view") {
			t.Errorf("%s: %v %v", typed, err, r.URL)
		}
	}
}

func TestCodes(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := context.Background()
	try := func(code string) error { return h.at("").Pair(ctx, code, "x") }
	refused := func(what, code string) {
		t.Helper()
		if err := try(code); err == nil || !strings.Contains(err.Error(), "isn't valid") {
			t.Errorf("%s: %v", what, err)
		}
	}
	refused("without a code", "")
	c := h.code()
	if err := try(" " + strings.ToLower(strings.ReplaceAll(c, "-", " ")) + "\n"); err != nil {
		t.Errorf("as people type it: %v", err)
	}
	refused("used", c)

	c = h.code()
	h.later(10 * time.Minute)
	refused("old", c)

	c = h.code()
	for range 5 {
		refused("guess", "AAAA-AAAA")
	}
	refused("the right one after five guesses", c)
	c = h.code()
	for range 4 {
		refused("guess", "AAAA-AAAA")
	}
	if err := try(c); err != nil {
		t.Errorf("after four: %v", err)
	}

	was := h.code()
	c = h.code()
	refused("replaced", was)
	// Two at once: one gets in.
	var wg sync.WaitGroup
	var in sync.Map
	for i := range 8 {
		wg.Go(func() {
			if try(c) == nil {
				in.Store(i, true)
			}
		})
	}
	wg.Wait()
	n := 0
	in.Range(func(any, any) bool { n++; return true })
	if n > 1 {
		t.Errorf("%d devices with one code", n)
	}
	if _, err := server.NewCode(t.TempDir(), time.Now(), false); err == nil {
		t.Error("a code without a server")
	}
}

func TestAccess(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := context.Background()
	one, two := h.pair("one"), h.pair("two\x1b[31m")
	ds, err := one.Devices(ctx)
	if err != nil || len(ds) != 2 || !ds[0].You || ds[1].You || strings.Contains(ds[1].Name, "\x1b") {
		t.Fatalf("%v %+v", err, ds)
	}
	if err := one.Remove(ctx, ds[1].ID); err != nil {
		t.Fatal(err)
	}
	calls := map[string]string{"POST /api/sync": "{}", "POST /api/code": "", "GET /api/devices": "", "DELETE /api/devices/self": "", "DELETE /api/devices/" + ds[0].ID: "",
		"GET /api/setup": "", "GET /api/similar/x": "", "PUT /api/setup/library": "{}", "PUT /api/setup/listenbrainz": `"x"`}
	ask := func(call, body string, head map[string]string) (int, string) {
		t.Helper()
		method, path, _ := strings.Cut(call, " ")
		r, _ := http.NewRequest(method, h.url+path, strings.NewReader(body))
		for k, v := range head {
			r.Header.Set(k, v)
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer a.Body.Close()
		b, _ := io.ReadAll(a.Body)
		return a.StatusCode, string(b)
	}
	for call, body := range calls {
		for what, head := range map[string]map[string]string{
			"no key": nil, "an empty key": {"Authorization": "Bearer "}, "a wrong key": {"Authorization": "Bearer nonsense"},
			"the key alone": {"Authorization": one.Key()}, "a withdrawn key": {"Authorization": "Bearer " + two.Key()}} {
			if code, _ := ask(call, body, head); code != http.StatusUnauthorized {
				t.Errorf("%s with %s: %d", call, what, code)
			}
		}
		for _, from := range []string{"https://evil.example", "null", "http://localhost:1"} {
			if code, _ := ask(call, body, map[string]string{"Authorization": "Bearer " + one.Key(), "Origin": from}); code != http.StatusForbidden {
				t.Errorf("%s from %s: %d", call, from, code)
			}
		}
	}
	if code, _ := ask("POST /api/pair", `{"code":"x"}`, map[string]string{"Origin": "https://evil.example"}); code != http.StatusForbidden {
		t.Errorf("pairing for another site: %d", code)
	}
	if code, _ := ask("GET /api/devices", "", map[string]string{"Authorization": "Bearer " + one.Key(), "Origin": h.url}); code != http.StatusOK {
		t.Errorf("its own page: %d", code)
	}
	if code, b := ask("GET /api/health", "", nil); code != http.StatusOK || strings.TrimSpace(b) != "{}" {
		t.Errorf("health: %d %s", code, b)
	}
	if code, _ := ask("POST /api/pair", `{"code":"`+strings.Repeat("x", 70<<10)+`"}`, nil); code != http.StatusBadRequest {
		t.Errorf("a long message: %d", code)
	}
	if err := two.Remove(ctx, "self"); !errors.Is(err, api.ErrKey) {
		t.Error(err)
	}
	if names, err := one.Similar(ctx, "a/b"); err != nil || len(names) != 1 || names[0] != "like a/b" {
		t.Error(names, err)
	}
	if err := one.SetUser(ctx, "x"); err == nil || err.Error() != "no such user" {
		t.Error(err)
	}

	// Over a new start, keys stay and the server is the same.
	a, _ := one.Sync(ctx, share.Request{})
	key := one.Key()
	h.start()
	one = h.at(key)
	if b, err := one.Sync(ctx, share.Request{}); err != nil || b.Server == "" || b.Server != a.Server {
		t.Errorf("%v %q %q", err, a.Server, b.Server)
	}
	for _, secret := range []string{key, two.Key()} {
		if strings.Contains(h.log.String(), secret) {
			t.Error("a key in the log")
		}
	}
	for _, f := range []string{"devices.json"} {
		if i, err := os.Stat(filepath.Join(h.dir, f)); err != nil || i.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f, err, i.Mode())
		}
	}
	// A damaged file isn't replaced: all devices would lose access.
	if err := os.WriteFile(filepath.Join(h.dir, "devices.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := server.New(server.Options{Dir: h.dir, Keeper: h.k}); err == nil {
		t.Error("started with a damaged file")
	}
}

func TestOtherAnswers(t *testing.T) {
	t.Parallel()
	for want, f := range map[string]http.HandlerFunc{
		"no idelia server":         func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") },
		"use that one":             func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "https://nas.example/api/sync", 301) },
		"isn't running (502)":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) },
		"no idelia server at this": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) },
	} {
		s := httptest.NewServer(f)
		c, _ := api.At(s.URL, "k")
		if _, err := c.Sync(context.Background(), share.Request{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, not %s", err, want)
		}
		s.Close()
	}
}

// Nobody waits for lists, and the server ends at once.
func TestWork(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.k.hold = make(chan struct{})
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- h.s.Run(ctx, l) }()
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	until("nothing at the start", func() bool { return h.k.count() == 1 })
	c := h.pair("one")
	h.k.due = server.Job{Lists: true, Again: true}
	for range 3 {
		if a, err := c.Sync(ctx, share.Request{}); err != nil || !a.Making {
			t.Errorf("%v %v", err, a.Making)
		}
	}
	h.k.due = server.Job{}
	h.k.hold <- struct{}{}
	until("the three together", func() bool { return h.k.count() == 2 })
	h.k.hold <- struct{}{}
	until("making stays", func() bool { a, _ := c.Sync(ctx, share.Request{}); return !a.Making })
	h.k.mu.Lock()
	b, _ := json.Marshal(h.k.jobs)
	h.k.mu.Unlock()
	if string(b) != `[{"Lists":true,"Again":false,"Hand":true,"Fetch":false},{"Lists":true,"Again":true,"Hand":false,"Fetch":false}]` {
		t.Errorf("%s", b)
	}
	h.k.due = server.Job{Lists: true}
	_, _ = c.Sync(ctx, share.Request{})
	until("one more", func() bool { return h.k.count() == 3 })
	stop() // in the middle of work
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(3 * time.Second):
		t.Error("it doesn't end")
	}
}
