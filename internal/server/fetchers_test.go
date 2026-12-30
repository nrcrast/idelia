package server_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
)

func (h *home) fetcher(name string) string {
	h.t.Helper()
	x, err := server.NewCode(h.dir, h.clock(), true)
	c := h.at("")
	if err == nil {
		err = c.Pair(context.Background(), x.Code, name)
	}
	if err != nil {
		h.t.Fatal(err)
	}
	return c.Key()
}

func call(t *testing.T, method, url, key, body string) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(method, url, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	a, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	defer a.Body.Close()
	b, _ := io.ReadAll(a.Body)
	return a.StatusCode, string(b)
}

// Each kind of key opens its own calls and no other.
func TestFetcherAccess(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.k.want("a")
	device, key := h.pair("laptop"), h.fetcher("robot")
	for _, x := range []string{"POST /api/sync", "POST /api/code", "GET /api/devices", "DELETE /api/devices/self", "GET /api/setup",
		"GET /api/similar/x", "PUT /api/setup/library", "PUT /api/setup/listenbrainz"} {
		method, path, _ := strings.Cut(x, " ")
		if code, _ := call(t, method, h.url+path, key, "{}"); code != http.StatusForbidden {
			t.Errorf("a fetcher and %s: %d", x, code)
		}
	}
	c := subsonic.NewCredentials("Beets", key)
	if code, _ := call(t, "GET", h.url+"/rest/ping.view?u=Beets&s="+c.Salt+"&t="+c.Token, "", ""); code != http.StatusUnauthorized {
		t.Errorf("a fetcher and music: %d", code)
	}
	for _, x := range []string{"GET /api/wanted", "PUT /api/fetched"} {
		method, path, _ := strings.Cut(x, " ")
		for what, want := range map[string]int{device.Key(): http.StatusForbidden, "": http.StatusUnauthorized, "nonsense": http.StatusUnauthorized, key: 200} {
			if code, _ := call(t, method, h.url+path, what, `{"items":[]}`); code != want && (want != 200 || code/100 != 2) {
				t.Errorf("%s with %q: %d, not %d", x, what, code, want)
			}
		}
	}
	ds, err := device.Devices(context.Background())
	if err != nil || len(ds) != 2 || ds[0].Fetcher || !ds[1].Fetcher {
		t.Fatalf("%v %+v", err, ds)
	}
	if code, _ := call(t, "PUT", h.url+"/api/fetched", key, `{"items":[{"artist":"A","album":"B","state":"waiting"}]}`); code != http.StatusNoContent || len(h.k.fetched[ds[1].ID]) != 1 {
		t.Errorf("%d %v", code, h.k.fetched)
	}
	for _, bad := range []string{`{"items":[{"artist":"A","album":"B","state":"lost"}]}`, `{"items":[{"album":"B","state":"waiting"}]}`, "x",
		`{"items":[` + strings.Repeat(`{"artist":"A","state":"waiting"},`, 2000) + `{"artist":"A","state":"waiting"}]}`} {
		if code, _ := call(t, "PUT", h.url+"/api/fetched", key, bad); code != http.StatusBadRequest {
			t.Errorf("%.60s: %d", bad, code)
		}
	}
	if err := device.Remove(context.Background(), ds[1].ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := call(t, "GET", h.url+"/api/wanted", key, ""); code != http.StatusUnauthorized || len(h.k.fetched[ds[1].ID]) != 0 {
		t.Errorf("withdrawn: %d %v", code, h.k.fetched)
	}
}

// A fetcher that waits gets news at once, an empty answer after a while, and
// doesn't keep the server from stopping.
func TestWaitingForNews(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	s, err := server.New(server.Options{Dir: h.dir, Keeper: h.k, Log: h.log, Limit: 4 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- s.Run(ctx, l) }()
	h.url = "http://" + l.Addr().String()
	key, device := h.fetcher("robot"), h.pair("laptop")

	type answer struct {
		code int
		body string
		took time.Duration
	}
	wait := func() chan answer {
		out := make(chan answer, 1)
		began := time.Now()
		go func() {
			code, b := call(t, "GET", h.url+"/api/wanted?after=a", key, "")
			out <- answer{code, b, time.Since(began)}
		}()
		time.Sleep(200 * time.Millisecond)
		return out
	}
	h.k.want("a")
	if x := <-wait(); x.code != http.StatusNoContent || x.took < time.Second {
		t.Errorf("nothing new: %+v", x)
	}
	w := wait()
	h.k.want("b")
	h.k.due = server.Job{Hand: true}
	if _, err := device.Sync(ctx, share.Request{}); err != nil {
		t.Fatal(err)
	}
	if x := <-w; x.code != http.StatusOK || !strings.Contains(x.body, `"tag":"b"`) || x.took > time.Second {
		t.Errorf("news: %+v", x)
	}
	h.k.mu.Lock()
	if n := len(h.k.jobs); n == 0 || !h.k.jobs[n-1].Fetch {
		t.Errorf("nobody works it out: %+v", h.k.jobs)
	}
	h.k.mu.Unlock()
	h.k.want("a")
	w = wait()
	stop()
	began := time.Now()
	select {
	case err := <-ended:
		if err != nil || time.Since(began) > time.Second {
			t.Error(err, time.Since(began))
		}
	case <-time.After(3 * time.Second):
		t.Error("it doesn't end")
	}
	if x := <-w; x.code != http.StatusNoContent {
		t.Errorf("at the end: %+v", x)
	}
}
