package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/hub"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/suggest"
)

// aHub is one with a music server, a ListenBrainz, and a command that keeps
// what is handed over.
type aHub struct {
	t   *testing.T
	o   app.HubOptions
	srv *subsonictest.Server
	z   *services
	out string
	lb  string
	mu  sync.Mutex
	now time.Time
}

func newHub(t *testing.T, albums ...subsonictest.Album) *aHub {
	t.Helper()
	h := &aHub{t: t, z: &services{}, now: time.Now()}
	lb := httptest.NewServer(h.z)
	t.Cleanup(lb.Close)
	h.lb = lb.URL
	h.srv = subsonictest.New(t, time.Minute, append(artists("Alpha"), albums...)...)
	dir := t.TempDir()
	h.out = filepath.Join(dir, "out")
	script := filepath.Join(dir, "take")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n[ -e \"$1.fail\" ] && { echo no room >&2; exit 1; }\ncat > \"$1.new\" && mv \"$1.new\" \"$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := withApart(t, h.srv, func(c *config.Config) {
		c.ListenBrainz = "me"
		c.Suggestions.HandOver = []string{script, h.out}
	})
	h.o = app.HubOptions{ConfigPath: c.ConfigPath, StateDir: filepath.Join(dir, "state"), CacheDir: t.TempDir(), ListenBrainz: listenbrainz.At(lb.URL, lb.URL, "test"),
		Now: func() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }}
	return h
}

func (h *aHub) do(in string, args ...string) (string, error) {
	var out bytes.Buffer
	o := h.o
	o.In, o.Out = strings.NewReader(in), &out
	err := app.Hub(context.Background(), o, args)
	return out.String(), err
}

type answer struct {
	Done, Unknown []string
	Shared        hub.Shared
	Lists         *suggest.Lists
	Made          time.Time
	Trouble       string
}

func (h *aHub) sync(more string, cs ...hub.Change) (a answer) {
	h.t.Helper()
	b, _ := json.Marshal(cs)
	out, err := h.do(fmt.Sprintf(`{"version":1,"changes":%s%s}`, b, more), "sync")
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		h.t.Fatal(err)
	}
	return a
}

func (h *aHub) handed() (m suggest.Message) {
	b, _ := os.ReadFile(h.out)
	_ = json.Unmarshal(b, &m)
	return m
}

func wants(id, artist, album string) hub.Change {
	return hub.Change{ID: id, At: time.Now(), Do: hub.Wish, Wish: &suggest.Wish{Artist: artist, Album: album}}
}

func TestHubSyncs(t *testing.T) {
	t.Parallel()
	h := newHub(t)
	if out, err := h.do("", "run"); err != nil || !strings.Contains(out, "tracks; 0 wishes") {
		t.Fatalf("%v %s", err, out)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			out, err := h.do(fmt.Sprintf(`{"version":1,"changes":[{"id":"c%d","at":"2026-12-27T20:00:00Z","do":"wish","wish":{"Artist":"A%d","Album":"B"}}]}`, i, i), "sync")
			if err != nil || !strings.Contains(out, fmt.Sprintf(`"done":["c%d"]`, i)) {
				t.Errorf("%v %s", err, out)
			}
		})
	}
	wg.Wait()
	a := h.sync("")
	if n := len(a.Shared.Reactions.Wishes); n != 20 || a.Lists == nil {
		t.Errorf("%d wishes, lists: %v", n, a.Lists != nil)
	}
	if n := len(h.handed().Wishes); n != 20 {
		t.Errorf("%d handed over", n)
	}
	made, _ := a.Made.MarshalText()
	if a := h.sync(`,"have":"` + string(made) + `"`); a.Lists != nil {
		t.Error("the same lists again")
	}
	if a := h.sync("", hub.Change{ID: "odd", Do: "dance"}); !slices.Equal(a.Unknown, []string{"odd"}) || len(a.Done) != 0 {
		t.Errorf("%+v", a)
	}

	before, _ := os.ReadFile(filepath.Join(h.o.StateDir, "hub.json"))
	for in, want := range map[string]string{"": "isn't a message", "{": "isn't a message", `{"version":1,"changes":[{"id":"x"`: "isn't a message", "[]": "isn't a message",
		`{"version":2}`: "update the hub"} {
		if out, err := h.do(in, "sync"); err == nil || !strings.Contains(err.Error(), want) || out != "" {
			t.Errorf("%q: %v %s", in, err, out)
		}
	}
	if after, _ := os.ReadFile(filepath.Join(h.o.StateDir, "hub.json")); !bytes.Equal(before, after) {
		t.Error("a broken message changed something")
	}
	// A damaged file isn't replaced.
	if err := os.WriteFile(filepath.Join(h.o.StateDir, "hub.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.do(`{"version":1}`, "sync"); err == nil || !strings.Contains(err.Error(), "can't be read") {
		t.Error(err)
	}
	if _, err := h.do("", "dance"); err == nil {
		t.Error("no such command")
	}
}

func TestHubRuns(t *testing.T) {
	t.Parallel()
	h := newHub(t, subsonictest.Album{ID: "va", Title: "Many", Artist: "Various Artists", By: "Newcomer 1", Tracks: []string{"Hit 1"}})
	h.sync("", wants("a", "Alpha", "Alpha album 1"), wants("b", "Beta", "Debut")) // makes the first lists
	m := h.handed()
	if len(m.Tracks) == 0 || len(m.Wishes) != 1 || m.Wishes[0].Artist != "Beta" || slices.ContainsFunc(m.Tracks, func(s suggest.Song) bool { return s.Title == "Hit 1" }) {
		t.Errorf("%+v", m)
	}
	a := h.sync("")
	if ws := a.Shared.Reactions.Wishes; len(ws) != 1 || ws[0].Artist != "Beta" || a.Trouble != "" {
		t.Errorf("%+v %s", ws, a.Trouble)
	}
	monday := a.Lists.Monday

	// A week later nobody has opened idelia. While something is down, the old
	// list stays.
	h.now = h.now.AddDate(0, 0, 7)
	h.srv.SetDown(true)
	_, err := h.do("", "run")
	if err == nil || !strings.Contains(err.Error(), "can't read") || strings.Contains(err.Error(), "t=") {
		t.Errorf("server down: %v", err)
	}
	if a := h.sync(""); !a.Lists.Monday.Equal(monday) || !strings.Contains(a.Trouble, "no new lists") {
		t.Errorf("%v %s", a.Lists.Monday, a.Trouble)
	}
	h.srv.SetDown(false)
	_, _ = h.do("", "run")
	next := monday.AddDate(0, 0, 7)
	if a := h.sync(""); !a.Lists.Monday.Equal(next) || a.Trouble != "" || h.handed().Week != next.Format(time.DateOnly) {
		t.Errorf("%v %s %s", a.Lists.Monday, a.Trouble, h.handed().Week)
	}

	// What can't be handed over is told, and comes with the next run.
	fail := h.out + ".fail"
	if err := os.WriteFile(fail, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.sync("", wants("c", "Carol", "Debut"))
	if a := h.sync(""); !strings.Contains(a.Trouble, "no room") {
		t.Error(a.Trouble)
	}
	os.Remove(fail)
	if _, err := h.do("", "run"); err != nil || len(h.handed().Wishes) != 2 {
		t.Errorf("%v %+v", err, h.handed().Wishes)
	}
}

// The lists of a computer that joins count, so that no song comes twice.
func TestHubTakesWeeksOver(t *testing.T) {
	t.Parallel()
	h := newHub(t)
	last := suggest.Monday(h.now).AddDate(0, 0, -7*9).Format(time.DateOnly)
	h.sync(`,"weeks":[{"Monday":"`+last+`","For":"","Tracks":[{"Title":"Hit 0","Artist":"Newcomer 0"}]}]`, wants("a", "Beta", ""))
	a := h.sync("")
	if len(a.Lists.Week) == 0 || slices.ContainsFunc(a.Lists.Week, func(t suggest.Track) bool { return t.Title == "Hit 0" }) {
		t.Errorf("%+v", a.Lists.Week)
	}
}

// hubProcess is "idelia hub sync" for the hub in dir.
func hubProcess(dir string) int {
	lb, _ := os.ReadFile(filepath.Join(dir, "lb"))
	err := app.Hub(context.Background(), app.HubOptions{ConfigPath: os.Args[1], CacheDir: os.Args[2], StateDir: filepath.Join(dir, "state"),
		ListenBrainz: listenbrainz.At(string(lb), string(lb), "test"), In: os.Stdin, Out: os.Stdout}, []string{"sync"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "idelia:", err)
		return 1
	}
	return 0
}
