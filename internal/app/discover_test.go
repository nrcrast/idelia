package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// services is a fake ListenBrainz: the user plays Alpha and Beta, to which six
// artists are similar.
type services struct {
	asked atomic.Int32
	down  atomic.Bool
}

func (z *services) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	z.asked.Add(1)
	if z.down.Load() {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	now := time.Now()
	type m = map[string]any
	var others, users, abouts []any
	for i := range 6 {
		id := fmt.Sprint("n", i)
		others = append(others, m{"artist_mbid": id, "name": "Newcomer " + fmt.Sprint(i), "score": 90 - i})
		users = append(users, m{"artist_mbid": id, "total_user_count": 25000 + i})
		abouts = append(abouts, m{"artist_mbid": id, "tag": m{"artist": []any{m{"tag": "slowcore", "genre_mbid": "g"}}}})
	}
	var v any
	switch p := r.URL.Path; {
	case strings.Contains(p, "nobody"):
		w.WriteHeader(http.StatusNotFound)
		return
	case p == "/1/user/me/listens":
		v = m{"payload": m{"listens": []any{m{"listened_at": 1}}}}
	case p == "/1/stats/user/me/artists":
		v = m{"payload": m{"total_artist_count": 2, "to_ts": now.Unix(), "artists": []any{
			m{"artist_mbid": "alpha", "artist_name": "Alpha", "listen_count": 300}, m{"artist_mbid": "beta", "artist_name": "Beta", "listen_count": 200}}}}
	case p == "/similar-artists/json":
		v = others
	case p == "/1/popularity/artist":
		v = users
	case p == "/1/metadata/artist/":
		v = abouts
	case strings.HasPrefix(p, "/1/lb-radio/artist/"):
		id := strings.TrimPrefix(p, "/1/lb-radio/artist/")
		v = m{id: []any{m{"recording_mbid": id + "-hit", "total_listen_count": 9}}}
	case p == "/1/metadata/recording/":
		out := m{}
		for i := range 6 {
			out[fmt.Sprintf("n%d-hit", i)] = m{"recording": m{"name": fmt.Sprint("Hit ", i), "first_release_date": "1990-01-01", "length": 200400}, "release": m{"name": fmt.Sprint("Debut ", i), "year": 1990}}
		}
		v = out
	case p == "/1/explore/fresh-releases/":
		rel := func(id, artist, title string, days int) m {
			return m{"release_group_mbid": title, "artist_mbids": []string{id}, "artist_credit_name": artist, "release_name": title,
				"release_group_primary_type": "Album", "release_date": now.AddDate(0, 0, days).Format(time.DateOnly)}
		}
		v = m{"payload": m{"releases": []any{rel("alpha", "Alpha", "Alpha Returns", -3), rel("n5", "Newcomer 5", "Soon", 9)}}}
	default:
		w.WriteHeader(http.StatusTeapot)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func TestNewMusic(t *testing.T) {
	t.Parallel()
	needMPV(t)
	z := &services{}
	lb := httptest.NewServer(z)
	defer lb.Close()
	srv := subsonictest.New(t, time.Minute, artists("Alpha")...)
	o := withServer(t, srv)
	o.ListenBrainz = listenbrainz.At(lb.URL, lb.URL, "test")
	o.CheckEvery = 50 * time.Millisecond
	links := make(chan string, 9)
	var noBrowser atomic.Bool
	o.OpenLink = func(l string) error {
		links <- l
		if noBrowser.Load() {
			return errors.New("none")
		}
		return nil
	}
	s := startHome(t, 140, 40, o)
	s.sees("Alpha album")

	// Nothing is asked before there is a name.
	s.press("7")
	s.sees("It needs your ListenBrainz user name")
	if n := z.asked.Load(); n != 0 {
		t.Fatalf("asked %d times", n)
	}
	s.press("enter")
	s.sees("ListenBrainz learns this name")
	s.press("n", "o", "b", "o", "d", "y", "enter")
	s.sees("no user", "Press r to try again")
	s.press("enter")
	for range "nobody" {
		s.press("backspace")
	}
	s.press("m", "e", "enter")
	s.sees("This week", "Newcomer 0", "Hit 0", "like Alpha, Beta", "New releases", "Alpha Returns", "played 300 times", "New releases · similar artists", "coming", "New artists", "slowcore", "week of")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.ListenBrainz == "me" })

	// Why, opening, and the wishlist.
	s.press("g", "i")
	s.sees("why?", "Similar to Alpha", "played 300 times in all", "Debut", "qobuz.com/us-en/search/albums/Newcomer%20")
	s.press("esc", "enter")
	s.sees("Qobuz opens in your browser")
	if l := <-links; !strings.HasPrefix(l, "https://www.qobuz.com/us-en/search/albums/Newcomer%20") || !strings.Contains(l, "Debut%20") {
		t.Error(l)
	}
	noBrowser.Store(true)
	s.press("enter")
	s.sees("No browser opened. The page is https://www.qobuz.com/")
	s.press("w")
	s.sees("is on your wishlist", "Wishlist", "on Debut", "wishlist · like")
	first := func() string { // the artist in the first row
		for _, l := range strings.Split(s.now(), "\n") {
			if _, rest, ok := strings.Cut(l, "Newcomer "); ok {
				return "Newcomer " + strings.Fields(rest)[0]
			}
		}
		return ""
	}
	wished := first()

	// Known artists and others go away, and come back. The cursor stays near.
	s.press("down", "y")
	s.sees("Newcomer 1 won't be suggested again, because you know them")
	s.loses("Hit 1")
	s.press("x") // the next row
	s.sees("Alpha Returns won't be shown again. Press u")
	s.press("u")
	s.sees("Taken back")
	s.press("g", "x")
	s.sees("Newcomer 0 won't be suggested again. Press u")
	s.press("u")
	s.sees("Taken back", "Hit 0")

	// Settings change the lists, without asking for the answers again.
	asked := z.asked.Load()
	s.press("t")
	s.sees("lately ────●──── in the past", "famous ────●──── rare", "‹ 60 days ›")
	s.press("right", "down", "left", "down", "enter")
	s.sees("Genres:")
	for _, k := range "slowcore" {
		s.press(string(k))
	}
	s.press("enter")
	s.sees("lately ──────●── in the past", "famous ──●────── rare", "slowcore")
	s.press("esc")
	s.loses("This week")
	s.sees("Alpha Returns", "Wishlist")
	if n := z.asked.Load(); n != asked {
		t.Errorf("asked %d times more", n-asked)
	}
	s.press("g")
	s.press("t", "down", "down", "enter")
	for range "slowcore" {
		s.press("backspace")
	}
	s.press("enter")
	s.sees("none")
	s.press("esc")
	s.sees("This week", "Hit 2")

	// All that stays, also without ListenBrainz, and Home has some of it.
	s.quit()
	z.down.Store(true)
	old, err := os.ReadFile(filepath.Join(o.CacheDir, "suggest.json"))
	if err != nil {
		t.Fatal(err)
	}
	yesterday := strings.Replace(string(old), time.Now().Format(`"Made":"2006-01-02`), time.Now().AddDate(0, 0, -3).Format(`"Made":"2006-01-02`), 1)
	if err := os.WriteFile(filepath.Join(o.CacheDir, "suggest.json"), []byte(yesterday), 0o600); err != nil {
		t.Fatal(err)
	}
	s = startHome(t, 140, 40, o)
	s.sees("This week", "Hit ", "Stations")
	s.press("7")
	s.sees("Alpha Returns", "Wishlist", "on Debut")

	// A wish that is in the library is done, and plays.
	n := strings.TrimPrefix(wished, "Newcomer ")
	srv.Drop(subsonictest.Album{ID: "got", Title: "Debut " + n, Artist: wished, Tracks: []string{"Hit " + n}})
	srv.Scan()
	s.sees("in your library")
	s.loses("Wishlist")
	s.quit()
	var kept struct{ Known, No []string }
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(o.QueuePath), "reactions.json"))
	if err := json.Unmarshal(b, &kept); err != nil || len(kept.Known) != 1 || len(kept.No) != 0 || slices.Contains(kept.Known, "") {
		t.Errorf("%s %v", b, err)
	}
}
