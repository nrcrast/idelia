package listenbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c := At(s.URL, s.URL, "test")
	c.pause = time.Millisecond
	return c
}

func TestListensInPages(t *testing.T) {
	now := time.Now().Unix()
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "idelia/test" {
			t.Errorf("agent %q", r.Header.Get("User-Agent"))
		}
		before, _ := strconv.ParseInt(r.URL.Query().Get("max_ts"), 10, 64)
		var ls []any
		for at := min(before-1, now); at > now-2500 && len(ls) < 1000; at-- {
			ls = append(ls, map[string]any{"listened_at": at, "track_metadata": map[string]any{"artist_name": "A\x1b & B",
				"mbid_mapping": map[string]any{"artists": []any{map[string]any{"artist_mbid": "a", "artist_credit_name": "A\x1b"}}}}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"listens": ls}})
	})
	ls, err := c.Listens(context.Background(), "someone", time.Unix(now-1999, 0))
	if err != nil || len(ls) != 2000 {
		t.Fatalf("%d %v", len(ls), err)
	}
	if ls[0].Artist != "A" || ls[0].ArtistID != "a" {
		t.Errorf("%+v", ls[0])
	}
	if ls, err = c.Listens(context.Background(), "someone", time.Unix(0, 0)); err != nil || len(ls) != 2500 {
		t.Errorf("until the first: %d %v", len(ls), err)
	}
}

func TestArtistsInOrder(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		var as []any
		for i := offset; i < min(offset+100, 250); i++ {
			as = append(as, map[string]any{"artist_name": fmt.Sprint(i), "listen_count": 1000 - i, "artist_mbid": nil})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"artists": as, "total_artist_count": 250, "to_ts": 77}})
	})
	as, until, err := c.Artists(context.Background(), "someone")
	if err != nil || len(as) != 250 || until.Unix() != 77 {
		t.Fatalf("%d %v %v", len(as), until, err)
	}
	for i, a := range as {
		if a.Name != fmt.Sprint(i) {
			t.Fatalf("place %d has %s", i, a.Name)
		}
	}
}

func TestBusyAndMissing(t *testing.T) {
	var n atomic.Int32
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "nobody"):
			w.WriteHeader(http.StatusNotFound)
		case strings.Contains(r.URL.Path, "newcomer"):
			w.WriteHeader(http.StatusNoContent)
		case n.Add(1) == 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case n.Load() == 2:
			w.Header().Set("X-RateLimit-Reset-In", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			fmt.Fprint(w, `[{"artist_mbid":"a","total_user_count":5},{"artist_mbid":"b","total_user_count":null}]`)
		}
	})
	ctx := context.Background()
	if _, _, err := c.Artists(ctx, "nobody"); !errors.Is(err, ErrNoUser) {
		t.Errorf("nobody: %v", err)
	}
	if as, _, err := c.Artists(ctx, "newcomer"); err != nil || len(as) != 0 {
		t.Errorf("newcomer: %v %v", as, err)
	}
	if l, err := c.Listeners(ctx, []string{"a", "b"}); err != nil || len(l) != 1 || l["a"] != 5 {
		t.Errorf("busy twice: %v %v", l, err)
	}
}

func TestErrorsDontHoldTheUserName(t *testing.T) {
	c := At("http://127.0.0.1:1", "http://127.0.0.1:1", "test")
	c.pause = time.Millisecond
	if _, _, err := c.Artists(context.Background(), "someone"); err == nil || strings.Contains(err.Error(), "someone") {
		t.Errorf("%v", err)
	}
}

func TestReleasesOnceAndInRange(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		end, _ := time.Parse(time.DateOnly, r.URL.Query().Get("release_date"))
		var rs []any
		for i := 0; i <= 30; i++ { // both ends, so some come twice
			d := end.AddDate(0, 0, -i).Format(time.DateOnly)
			rs = append(rs, map[string]any{"release_group_mbid": d, "release_date": d})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"releases": rs}})
	})
	to := time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC)
	rs, err := c.Releases(context.Background(), to.AddDate(0, 0, -44), to)
	if err != nil || len(rs) != 45 {
		t.Errorf("%d %v", len(rs), err)
	}
}

func TestAbout(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"artist_mbid":"a","rels":{"streaming":"https://www.qobuz.com/x","lyrics":"https://elsewhere.example/"},
			"tag":{"artist":[{"tag":"seen live"},{"tag":"slowcore","genre_mbid":"g"}]}}]`)
	})
	m, err := c.About(context.Background(), []string{"a"})
	if err != nil || fmt.Sprint(m) != "map[a:{[slowcore] https://www.qobuz.com/x}]" {
		t.Errorf("%v %v", m, err)
	}
}

// When the server has had enough, all requests wait, not only the refused one.
func TestHoldsBack(t *testing.T) {
	for name, refuse := range map[string]bool{"refused": true, "nearly used up": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var told time.Time
			early, n := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				n++
				if n == 1 {
					told = time.Now()
					w.Header().Set("X-RateLimit-Remaining", "3")
					w.Header().Set("X-RateLimit-Reset-In", "0") // and one second to be safe
					if refuse {
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
				} else if time.Since(told) < 900*time.Millisecond {
					early++
				}
				_, _ = w.Write([]byte("{}"))
			}))
			defer srv.Close()
			c := At(srv.URL, srv.URL, "test")
			c.spacing = 50 * time.Millisecond
			if err := Each(6, func(int) error { var x any; return c.get(context.Background(), srv.URL, &x) }); err != nil {
				t.Fatal(err)
			}
			if early > 0 {
				t.Errorf("%d requests didn't wait", early)
			}
		})
	}
}

func TestSpacing(t *testing.T) {
	t.Parallel()
	c := At("", "", "test")
	c.spacing = 30 * time.Millisecond
	from := time.Now()
	_ = Each(6, func(int) error { return c.turn(context.Background()) })
	if d := time.Since(from); d < 150*time.Millisecond {
		t.Errorf("six requests started within %v", d)
	}
	c.hold(time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.turn(ctx); err == nil {
		t.Error("didn't stop waiting")
	}
}
