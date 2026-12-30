package server_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/subsonic"
)

// navidrome is a stand-in for the music server.
type navidrome struct {
	*httptest.Server
	mu    sync.Mutex
	calls []string
	form  url.Values // of the last one
	head  http.Header
}

const song = "0123456789"

func newNavidrome(t *testing.T) *navidrome {
	n := &navidrome{}
	n.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		n.mu.Lock()
		n.calls, n.form, n.head = append(n.calls, r.Method+" "+r.URL.Path), r.Form, r.Header.Clone()
		n.mu.Unlock()
		w.Header().Set("Set-Cookie", "nd=secret")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/rest/stream.view":
			switch r.Form.Get("id") {
			case "slow":
				for i := range song {
					_, _ = io.WriteString(w, song[i:i+1])
					w.(http.Flusher).Flush()
					time.Sleep(40 * time.Millisecond)
				}
			case "elsewhere":
				http.Redirect(w, r, "http://127.0.0.1:1/?"+r.URL.RawQuery, http.StatusFound)
			case "page":
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, "a router")
			default:
				w.Header().Set("Content-Type", "audio/flac")
				http.ServeContent(w, r, "", time.Time{}, strings.NewReader(song))
			}
		default:
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"ok","type":"navidrome"}}`)
		}
	}))
	t.Cleanup(n.Close)
	return n
}

func (n *navidrome) count() int { n.mu.Lock(); defer n.mu.Unlock(); return len(n.calls) }

func get(t *testing.T, address string, head map[string]string) (*http.Response, string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodGet, address, nil)
	for k, v := range head {
		r.Header.Set(k, v)
	}
	a, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Body.Close()
	b, _ := io.ReadAll(a.Body)
	return a, string(b)
}

// A page plays music with its key, and never sees the login.
func TestMusic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h, n := newHome(t), newNavidrome(t)
	h.k.lib = config.Library{Name: "Beets", Type: config.TypeSubsonic, URL: n.URL, User: "ann", Salt: "the-salt", Token: "the-token"}
	one, two := h.pair("one"), h.pair("two")
	client := func(library, key string) *subsonic.Client {
		c, err := subsonic.New(library, h.url, subsonic.NewCredentials(library, key))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := client("Beets", one.Key())
	if kind, err := c.Ping(ctx); err != nil || kind != "navidrome" {
		t.Fatal(kind, err)
	}
	if n.form.Get("u") != "ann" || n.form.Get("s") != "the-salt" || n.form.Get("t") != "the-token" || len(n.form["u"]) != 1 {
		t.Errorf("its login: %v", n.form)
	}
	if err := c.DeletePlaylist(ctx, "7"); err != nil || n.calls[len(n.calls)-1] != "POST /rest/deletePlaylist.view" || n.form.Get("id") != "7" {
		t.Errorf("%v %v %v", err, n.calls, n.form)
	}

	src, _ := c.Source(music.Track{ID: "x"})
	a, b := get(t, src, map[string]string{"Range": "bytes=3-5", "Cookie": "a=b", "Authorization": "Bearer " + one.Key()})
	if a.StatusCode != http.StatusPartialContent || b != "345" || a.Header.Get("Content-Range") != "bytes 3-5/10" || a.Header.Get("Content-Type") != "audio/flac" {
		t.Errorf("a part: %d %q %v", a.StatusCode, b, a.Header)
	}
	if n.head.Get("Cookie") != "" || n.head.Get("Authorization") != "" || a.Header.Get("Set-Cookie") != "" {
		t.Error("headers that nobody needs were passed on")
	}

	// What isn't passed on.
	asked := n.count()
	for what, address := range map[string]string{
		"deleting a user":   strings.Replace(src, "stream", "deleteUser", 1),
		"another path":      strings.Replace(src, "stream.view", "..%2Fapi%2Fuser", 1),
		"no key":            h.url + "/rest/stream.view?id=x&u=Beets",
		"the key as itself": h.url + "/rest/stream.view?id=x&u=Beets&p=" + one.Key(),
		"another library":   strings.Replace(src, "u=Beets", "u=Other", 1),
	} {
		if a, b := get(t, address, nil); a.StatusCode/100 != 4 || strings.Contains(b, "the-") {
			t.Errorf("%s: %d %s", what, a.StatusCode, b)
		}
	}
	if err := client("Beets", "nonsense").Check(ctx); !errors.Is(err, music.ErrRefused) {
		t.Errorf("a wrong key: %v", err)
	}
	if err := two.Remove(ctx, "self"); err != nil {
		t.Fatal(err)
	}
	if err := client("Beets", two.Key()).Check(ctx); !errors.Is(err, music.ErrRefused) {
		t.Errorf("a withdrawn key: %v", err)
	}
	if n.count() != asked {
		t.Errorf("the music server was asked: %v", n.calls[asked:])
	}

	src, _ = c.Source(music.Track{ID: "page"})
	if a, b := get(t, src, nil); a.StatusCode != http.StatusBadGateway || strings.Contains(b, "router") {
		t.Errorf("something else than music: %d %s", a.StatusCode, b)
	}

	// The login doesn't leave with a redirect, nor with an error.
	src, _ = c.Source(music.Track{ID: "elsewhere"})
	if a, b := get(t, src, nil); a.StatusCode != http.StatusBadGateway || a.Header.Get("Location") != "" || strings.Contains(b, "the-") {
		t.Errorf("a redirect: %d %s", a.StatusCode, b)
	}
	n.Close()
	if a, b := get(t, src, nil); a.StatusCode != http.StatusBadGateway || strings.Contains(b, "the-") {
		t.Errorf("it is off: %d %s", a.StatusCode, b)
	}
	if l := h.log.String(); strings.Contains(l, "the-") || strings.Contains(l, one.Key()) || !strings.Contains(l, "Beets doesn't answer") {
		t.Error(l)
	}
}

// A track may take longer than other answers, as it is read while it plays.
func TestLongStream(t *testing.T) {
	t.Parallel()
	h, n := newHome(t), newNavidrome(t)
	h.k.lib = config.Library{Name: "Beets", URL: n.URL, User: "ann", Salt: "s", Token: "t"}
	key := h.pair("one").Key()
	s, err := server.New(server.Options{Dir: h.dir, Keeper: h.k, Limit: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error)
	go func() { ended <- s.Run(ctx, l) }()
	c, _ := subsonic.New("Beets", "http://"+l.Addr().String(), subsonic.NewCredentials("Beets", key))
	src, _ := c.Source(music.Track{ID: "slow"})
	if a, b := get(t, src, nil); a.StatusCode != http.StatusOK || b != song {
		t.Errorf("%d %q", a.StatusCode, b)
	}
	cancel()
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

func TestOtherSites(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	key := h.pair("one").Key()
	ask := func(method string, head ...string) *http.Response {
		t.Helper()
		r, _ := http.NewRequest(method, h.url+"/api/devices", nil)
		r.Header.Set("Authorization", "Bearer "+key)
		for i := 0; i < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		a.Body.Close()
		return a
	}
	const site = "https://idelia.cra.st"
	if a := ask("OPTIONS", "Origin", site); a.StatusCode != http.StatusNoContent || a.Header.Get("Access-Control-Allow-Origin") != site || !strings.Contains(a.Header.Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("before: %d %v", a.StatusCode, a.Header)
	}
	if a := ask("GET", "Origin", site); a.StatusCode != http.StatusOK || a.Header.Get("Access-Control-Allow-Origin") != site || a.Header.Get("Access-Control-Allow-Credentials") != "" {
		t.Errorf("a call: %d %v", a.StatusCode, a.Header)
	}
	if a := ask("GET", "Origin", "http://behind.a.proxy", "Sec-Fetch-Site", "same-origin"); a.StatusCode != http.StatusOK {
		t.Errorf("its own page behind a proxy: %d", a.StatusCode)
	}
	for _, from := range []string{"https://evil.example", "http://idelia.cra.st", "https://idelia.cra.st.evil.example", "null"} {
		for _, method := range []string{"OPTIONS", "GET"} {
			if a := ask(method, "Origin", from, "Sec-Fetch-Site", "cross-site"); a.StatusCode != http.StatusForbidden || a.Header.Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("%s from %s: %d %v", method, from, a.StatusCode, a.Header)
			}
		}
	}
}

func TestPage(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	if a, b := get(t, h.url, nil); a.StatusCode != http.StatusOK || !strings.Contains(b, "without the web player") {
		t.Errorf("none: %d %s", a.StatusCode, b)
	}
	web := t.TempDir()
	for name, text := range map[string]string{"index.html": "<p>idelia", "idelia.wasm": "large", "idelia.wasm.gz": "small"} {
		if err := os.WriteFile(filepath.Join(web, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := server.New(server.Options{Dir: h.dir, Keeper: h.k, Web: web, Log: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	x := httptest.NewServer(s.Handler())
	t.Cleanup(x.Close)
	a, b := get(t, x.URL, nil)
	if p := a.Header.Get("Content-Security-Policy"); b != "<p>idelia" || p != "frame-ancestors 'none'" || a.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("%s %v", b, a.Header)
	}
	if a, b := get(t, x.URL+"/idelia.wasm", map[string]string{"Accept-Encoding": "gzip"}); b != "small" || a.Header.Get("Content-Encoding") != "gzip" || a.Header.Get("Content-Type") != "application/wasm" {
		t.Errorf("%s %v", b, a.Header)
	}
	for _, p := range []string{"/devices.json", "/..%2f" + filepath.Base(h.dir) + "/devices.json", "/nothing"} {
		if a, _ := get(t, x.URL+p, nil); a.StatusCode == http.StatusOK {
			t.Errorf("%s: %d", p, a.StatusCode)
		}
	}
	if a, _ := get(t, x.URL+"/api/nothing", nil); a.StatusCode != http.StatusNotFound || a.Header.Get("Content-Type") != "application/json" {
		t.Errorf("no such call: %d %v", a.StatusCode, a.Header)
	}
}
