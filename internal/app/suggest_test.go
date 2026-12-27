package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// brainz is a fake ListenBrainz: the user plays Alpha now, and has played
// Beta before. A Carol record was played, too.
type brainz struct {
	asked atomic.Int32
	now   time.Time
	down  atomic.Bool
}

func (z *brainz) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	z.asked.Add(1)
	if z.down.Load() {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	artist := func(id, name string, n int) map[string]any {
		return map[string]any{"artist_mbid": id, "artist_name": name, "name": name, "listen_count": n, "score": n}
	}
	var v any
	switch p := r.URL.Path; {
	case strings.Contains(p, "nobody"):
		w.WriteHeader(http.StatusNotFound)
		return
	case p == "/1/user/me/listens":
		ls := []any{}
		if len(r.URL.Query().Get("max_ts")) > 1 {
			for range 8 {
				ls = append(ls, map[string]any{"listened_at": z.now.Add(-time.Hour).Unix(), "track_metadata": map[string]any{"artist_name": "Alpha", "release_name": "First",
					"mbid_mapping": map[string]any{"artists": []any{map[string]any{"artist_mbid": "alpha", "artist_credit_name": "Alpha"}}}}},
					map[string]any{"listened_at": z.now.Add(-time.Hour).Unix(), "track_metadata": map[string]any{"artist_name": "Carol", "release_name": "Christmas Hits"}})
			}
			ls = append(ls, map[string]any{"listened_at": 1})
		}
		v = map[string]any{"payload": map[string]any{"listens": ls}}
	case p == "/1/stats/user/me/artists":
		v = map[string]any{"payload": map[string]any{"total_artist_count": 2, "to_ts": z.now.Unix(), "artists": []any{artist("beta", "Beta", 1200), artist("alpha", "Alpha", 30)}}}
	case p == "/similar-artists/json":
		v = []any{artist("new", "Newcomers", 9), artist("alpha", "Alpha", 5)}
	case p == "/1/popularity/artist":
		v = []any{map[string]any{"artist_mbid": "new", "total_user_count": 25000}, map[string]any{"artist_mbid": "alpha", "total_user_count": 25000}}
	case p == "/1/metadata/artist/":
		v = []any{map[string]any{"artist_mbid": "new", "rels": map[string]string{"streaming": "https://www.qobuz.com/new"},
			"tag": map[string]any{"artist": []any{map[string]any{"tag": "slowcore", "genre_mbid": "g"}}}}}
	case p == "/1/lb-radio/artist/new":
		v = map[string]any{"new": []any{map[string]any{"recording_mbid": "r1", "total_listen_count": 5}, map[string]any{"recording_mbid": "r2", "total_listen_count": 9}}}
	case p == "/1/metadata/recording/":
		rec := func(title string) map[string]any {
			return map[string]any{"recording": map[string]any{"name": title, "first_release_date": "1970-11-09"}, "release": map[string]any{"name": "Debut", "year": 1992}}
		}
		v = map[string]any{"r1": rec("Second Song"), "r2": rec("Hit")}
	case p == "/1/explore/fresh-releases/":
		rel := func(id, artist, title string, days int) map[string]any {
			return map[string]any{"release_group_mbid": title, "artist_mbids": []string{id}, "artist_credit_name": artist, "release_name": title,
				"release_group_primary_type": "Album", "release_date": z.now.AddDate(0, 0, days).Format(time.DateOnly)}
		}
		v = map[string]any{"payload": map[string]any{"releases": []any{rel("beta", "Beta", "Return", -3), rel("new", "Newcomers", "Debut", 9), rel("x", "Strangers", "Nope", -3)}}}
	default:
		w.WriteHeader(http.StatusTeapot)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func TestSuggest(t *testing.T) {
	z := &brainz{now: time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)}
	lb := httptest.NewServer(z)
	defer lb.Close()
	sv := subsonictest.New(t, time.Second, subsonictest.Album{ID: "1", Title: "First", Artist: "Alpha", Tracks: []string{"x"}})
	sv.SetSimilar("Alpha", "Newcomers", "Only Once")
	dir := t.TempDir()
	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	path := filepath.Join(dir, "config.yaml")
	c := config.Config{Libraries: []config.Library{{Name: "Home", Type: config.TypeSubsonic, URL: sv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token}}}
	if err := config.Save(path, c); err != nil {
		t.Fatal(err)
	}
	now := z.now
	run := func(args ...string) (string, string, error) {
		var out, notes bytes.Buffer
		err := Suggest(context.Background(), SuggestOptions{ConfigPath: path, CacheDir: dir, WeeksPath: filepath.Join(dir, "weeks.json"), Now: now, Out: &out, Notes: &notes,
			ListenBrainz: listenbrainz.At(lb.URL, lb.URL, "test")}, args)
		return out.String(), notes.String(), err
	}

	// Without a name nothing is asked, and a wrong name isn't kept.
	if _, _, err := run(); err == nil || !strings.Contains(err.Error(), "--user") || z.asked.Load() != 0 {
		t.Fatalf("no name: %v, asked %d times", err, z.asked.Load())
	}
	if _, _, err := run("--user", "nobody"); err == nil || !strings.Contains(err.Error(), "no user") {
		t.Fatalf("wrong name: %v", err)
	}
	if c, _ := config.Load(path); c.ListenBrainz != "" {
		t.Fatalf("kept %q", c.ListenBrainz)
	}

	got, _, err := run("--user", "me", "--links")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1  Newcomers · 25,000 listeners · slowcore", "Alpha (8 plays lately)", "Beta (1,200 plays in all)", "https://www.qobuz.com/new"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, wrong := range []string{"Carol", "Only Once", "  2  "} {
		if strings.Contains(got, wrong) {
			t.Errorf("%q in\n%s", wrong, got)
		}
	}

	// The answers are used again for a day, by both lists.
	asked := z.asked.Load()
	got, _, err = run("--new")
	if err != nil || z.asked.Load() != asked {
		t.Fatalf("%v, asked again: %v", err, z.asked.Load() != asked)
	}
	for _, want := range []string{"17 May  Beta – Return\n          played 1,200 times", "29 May  Newcomers – Debut · coming\n          similar to "} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if got, _, _ = run("--new", "--coming=false"); strings.Contains(got, "Debut") {
		t.Errorf("coming in\n%s", got)
	}
	if got, _, _ = run("--without", "slowcore"); !strings.HasPrefix(got, "Nothing found") {
		t.Errorf("slowcore in\n%s", got)
	}
	if i, err := os.Stat(filepath.Join(dir, "suggest.json")); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", i, err)
	}

	// A week's tracks stay, and their artists then stay away for four weeks.
	list, _, err := run("--tracks")
	if err != nil || !strings.Contains(list, "week of 18 May") || !strings.Contains(list, "1  Newcomers – Hit · Debut (1970)") || !strings.Contains(list, "2  Newcomers – Second Song") {
		t.Fatalf("%v\n%s", err, list)
	}
	asked = z.asked.Load()
	if again, _, _ := run("--tracks"); again != list || z.asked.Load() != asked {
		t.Errorf("not the same list:\n%s", again)
	}
	if one, _, _ := run("--tracks", "--count", "1"); strings.Contains(one, "Second Song") || !strings.Contains(one, "Hit") {
		t.Errorf("one track:\n%s", one)
	}
	now = z.now.AddDate(0, 0, 7)
	if got, _, err := run("--tracks", "--last-week"); err != nil || !strings.Contains(got, "week of 18 May") || !strings.Contains(got, "Newcomers") {
		t.Errorf("last week: %v\n%s", err, got)
	}
	now = z.now
	if got, _, err := run("--tracks", "--last-week"); err != nil || !strings.Contains(got, "No tracks were chosen in the week of 11 May") {
		t.Errorf("no list last week: %v\n%s", err, got)
	}
	if _, _, err := run("--last-week"); err == nil {
		t.Error("--last-week alone")
	}
	for weeks, there := range map[int]bool{1: false, 4: false, 5: true} {
		now = z.now.AddDate(0, 0, 7*weeks)
		keep, _ := os.ReadFile(filepath.Join(dir, "weeks.json"))
		got, _, err := run("--tracks")
		if err != nil || strings.Contains(got, "Newcomers") != there {
			t.Errorf("after %d weeks: %v\n%s", weeks, err, got)
		}
		// The one song of the first week doesn't return with its artist.
		if strings.Contains(got, "– Hit") || strings.Contains(got, "Second Song") != there {
			t.Errorf("songs after %d weeks:\n%s", weeks, got)
		}
		_ = os.WriteFile(filepath.Join(dir, "weeks.json"), keep, 0o600)
	}
	now = z.now

	// A server that is gone doesn't lead to a list of music the user has.
	sv.SetDown(true)
	if _, notes, err := run("--refresh"); err == nil || !strings.Contains(notes, "Home can't be read") {
		t.Errorf("server down: %v %q", err, notes)
	}
	sv.SetDown(false)
	z.down.Store(true)
	now = now.Add(25 * time.Hour)
	if _, _, err := run(); err == nil || !strings.Contains(err.Error(), "ListenBrainz answered 500") {
		t.Errorf("ListenBrainz down: %v", err)
	}
}
