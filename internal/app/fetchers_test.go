package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/share"
)

// robot is a program that fetches music. It knows no more than docs/fetchers.md
// tells.
type robot struct {
	t        *testing.T
	url, key string
	tag      string
}

type wanted struct {
	Tag    string
	Tracks []struct{ Artist, Title string }
	Wishes []struct{ Artist, Album string }
}

func (h *aServer) robot(t *testing.T) *robot {
	t.Helper()
	var out bytes.Buffer
	if err := app.Pair(app.ServeOptions{Out: &out}, []string{"--data", h.dir, "--fetcher"}); err != nil {
		t.Fatal(err)
	}
	code, rest, _ := strings.Cut(out.String(), "\n")
	if !strings.Contains(rest, "program that fetches music") {
		t.Errorf("%s", rest)
	}
	r := &robot{t: t, url: h.web.URL}
	var got struct{ Key string }
	r.call("POST", "/api/pair", map[string]any{"code": code, "name": "robot", "fetcher": true}, &got)
	r.key = got.Key
	return r
}

func (r *robot) call(method, path string, in, out any) int {
	r.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	q, _ := http.NewRequest(method, r.url+path, body)
	q.Header.Set("Authorization", "Bearer "+r.key)
	a, err := http.DefaultClient.Do(q)
	if err != nil {
		r.t.Fatal(err)
	}
	defer a.Body.Close()
	b, _ := io.ReadAll(a.Body)
	if a.StatusCode/100 != 2 {
		r.t.Fatalf("%s %s: %d %s", method, path, a.StatusCode, b)
	}
	if out != nil && a.StatusCode == http.StatusOK {
		if err := json.Unmarshal(b, out); err != nil {
			r.t.Fatal(err)
		}
	}
	return a.StatusCode
}

// wants waits for a list that is right.
func (r *robot) wants(what string, ok func(wanted) bool) wanted {
	r.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; {
		var w wanted
		r.call("GET", "/api/wanted?after="+r.tag, nil, &w)
		if w.Tag != "" {
			r.tag = w.Tag
		}
		if ok(w) {
			return w
		}
		if time.Now().After(end) {
			r.t.Fatalf("%s: %+v", what, w)
		}
	}
}

func (r *robot) says(items ...map[string]string) {
	r.t.Helper()
	if items == nil {
		items = []map[string]string{}
	}
	r.call("PUT", "/api/fetched", map[string]any{"items": items}, nil)
}

// A program learns what is wanted and says how far it is, and the screens of a
// terminal and a browser follow.
func TestFetchers(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.setUp(t)
	c := mustLoad(t, h.dir+"/config.yaml") // no command is needed
	c.Suggestions.HandOver = nil
	if err := config.Save(h.dir+"/config.yaml", c); err != nil {
		t.Fatal(err)
	}
	h.run(t)
	other := h.client(t)
	wish := func(id, artist, album string) {
		t.Helper()
		if _, err := other.Sync(context.Background(), share.Request{Version: share.Version, Changes: []share.Change{wants(id, artist, album)}}); err != nil {
			t.Fatal(err)
		}
	}
	wish("a", "Somebody", "Elsewhere")
	r := h.robot(t)
	w := r.wants("the week and the wish", func(w wanted) bool { return len(w.Tracks) > 0 && len(w.Wishes) == 1 })
	track := map[string]string{"artist": strings.ToUpper(w.Tracks[0].Artist), "title": w.Tracks[0].Title}
	album := map[string]string{"artist": w.Wishes[0].Artist, "album": w.Wishes[0].Album}
	is := func(x map[string]string, state, why string) map[string]string {
		return map[string]string{"artist": x["artist"], "title": x["title"], "album": x["album"], "state": state, "why": why}
	}

	s := startHome(t, 150, 44, h.computer(t))
	b := openPage(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL)
	b.sees("Code")
	b.paste(h.code(t))
	b.press("enter")
	b.sees("1 Home")
	s.press("7")
	b.press("7")
	s.sees("Elsewhere")
	b.sees("Elsewhere")
	for _, x := range [][2]string{{"searching", "downloading · like"}, {"downloading", "searching · like"}, {"waiting", "fetched · like"}} {
		track := strings.TrimSuffix(x[1], " · like")
		r.says(is(album, x[0], ""), is(map[string]string{"artist": w.Tracks[0].Artist, "title": w.Tracks[0].Title}, track, ""))
		s.sees(x[1], x[0])
		b.sees(x[1], x[0])
	}
	r.says(is(track, "not-found", "nobody shares it"), is(album, "fetched", "import it"))
	s.sees("not found · like", "fetched")
	s.press("g", "i")
	s.sees("Fetching", "not found: nobody shares it")
	s.press("esc", "1")
	s.sees("not found · like") // on Home, too

	// While it waits, a new wish comes at once.
	got := make(chan wanted, 1)
	go func() {
		got <- r.wants("the new wish", func(w wanted) bool { return len(w.Wishes) == 2 })
	}()
	wish("b", "Another", "Later")
	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("no news")
	}

	// It is among the devices. Without access, its states are gone.
	s.toServer()
	s.sees("Fetcher robot", "learns what you want")
	s.press("esc", "esc", "7")
	ds, err := other.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Fetcher {
			err = other.Remove(context.Background(), d.ID)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	s.loses("not found")
}
