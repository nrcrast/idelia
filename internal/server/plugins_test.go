package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
)

func (h *home) plugin(name string) string {
	h.t.Helper()
	x, err := server.NewCode(h.dir, h.clock(), true)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.at("").Pair(context.Background(), x.Code, "laptop"); err == nil || !strings.Contains(err.Error(), "is for a plugin") {
		h.t.Errorf("a device with a plugin's code: %v", err)
	}
	code, b := call(h.t, "POST", h.url+"/api/pair", "", `{"code":"`+x.Code+`","name":"`+name+`","may":["wanted"]}`)
	var got struct{ Key string }
	if json.Unmarshal([]byte(b), &got) != nil || got.Key == "" {
		h.t.Fatalf("%d %s", code, b)
	}
	return got.Key
}

// Neither a device's code nor a server that knows no plugins gives a program
// more access.
func TestPluginStaysOne(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.k.want("a")
	c := h.code()
	if code, b := call(t, "POST", h.url+"/api/pair", "", `{"code":"`+c+`","name":"robot","may":["wanted"]}`); code != http.StatusForbidden || !strings.Contains(b, "is for a device") {
		t.Errorf("%d %s", code, b)
	}
	if err := h.at("").Pair(context.Background(), c, "laptop"); err != nil {
		t.Error("the code is still good: ", err)
	}
	key := h.plugin("robot")
	b, err := os.ReadFile(filepath.Join(h.dir, "devices.json"))
	var old struct{ Devices []struct{ Name, Key string } } // as before there were plugins
	if err != nil || json.Unmarshal(b, &old) != nil || len(old.Devices) != 1 || old.Devices[0].Name != "laptop" {
		t.Errorf("%v %+v", err, old)
	}
	h.start()
	if code, _ := call(t, "GET", h.url+"/api/wanted", key, ""); code != http.StatusOK {
		t.Errorf("after a new start: %d", code)
	}
	if code, _ := call(t, "GET", h.url+"/api/devices", key, ""); code != http.StatusForbidden {
		t.Errorf("after a new start, as a device: %d", code)
	}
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
func TestPluginAccess(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.k.want("a")
	device, key := h.pair("laptop"), h.plugin("robot")
	for _, x := range []string{"POST /api/sync", "POST /api/code", "GET /api/devices", "DELETE /api/devices/self", "GET /api/setup",
		"GET /api/similar/x", "PUT /api/setup/library", "PUT /api/setup/listenbrainz"} {
		method, path, _ := strings.Cut(x, " ")
		if code, _ := call(t, method, h.url+path, key, "{}"); code != http.StatusForbidden {
			t.Errorf("a plugin and %s: %d", x, code)
		}
	}
	c := subsonic.NewCredentials("Beets", key)
	if code, _ := call(t, "GET", h.url+"/rest/ping.view?u=Beets&s="+c.Salt+"&t="+c.Token, "", ""); code != http.StatusUnauthorized {
		t.Errorf("a plugin and music: %d", code)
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
	if err != nil || len(ds) != 2 || len(ds[0].May) > 0 || len(ds[1].May) == 0 {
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

// A plugin that waits gets news at once, an empty answer after a while, and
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
	key, device := h.plugin("robot"), h.pair("laptop")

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

// A plugin gets only permissions that there are, and the code stays good for
// one that asks again.
func TestUnknownPermission(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	x, err := server.NewCode(h.dir, h.clock(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, may := range []string{`["wanted","everything"]`, `[""]`, `[]`} {
		if code, b := call(t, "POST", h.url+"/api/pair", "", `{"code":"`+x.Code+`","name":"robot","may":`+may+`}`); code != http.StatusForbidden {
			t.Errorf("%s: %d %s", may, code, b)
		}
	}
	if code, b := call(t, "POST", h.url+"/api/pair", "", `{"code":"`+x.Code+`","name":"robot","may":["wanted"]}`); code != http.StatusOK {
		t.Errorf("%d %s", code, b)
	}
}

// A program that was paired before there were permissions keeps its access,
// and gets no more.
func TestPluginFromBefore(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.k.want("a")
	device := h.pair("laptop")
	path := filepath.Join(h.dir, "devices.json")
	var kept map[string]any
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &kept) != nil {
		t.Fatal(err)
	}
	kept["Fetchers"] = []map[string]any{{"ID": "old", "Name": "robot", "Key": "OLDKEY", "User": "me"}}
	b, _ = json.Marshal(kept)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time from the file as it is written now
		h.start()
		if code, _ := call(t, "GET", h.url+"/api/wanted", "OLDKEY", ""); code != http.StatusOK {
			t.Errorf("wanted: %d", code)
		}
		if code, _ := call(t, "GET", h.url+"/api/devices", "OLDKEY", ""); code != http.StatusForbidden {
			t.Errorf("devices: %d", code)
		}
		ds, err := h.at(device.Key()).Devices(context.Background())
		if err != nil || len(ds) != 2 || len(ds[1].May) != 1 || ds[1].May[0] != "wanted" {
			t.Errorf("%v %+v", err, ds)
		}
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "Fetchers") || !strings.Contains(string(b), `"Plugins"`) {
		t.Errorf("%s", b)
	}
}
