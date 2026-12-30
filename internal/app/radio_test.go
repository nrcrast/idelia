package app_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// artists returns three albums each by artists with these names.
func artists(names ...string) (out []subsonictest.Album) {
	for _, n := range names {
		for i := range 3 {
			al := subsonictest.Album{ID: fmt.Sprint(n, i), Title: fmt.Sprint(n, " album ", i), Artist: n}
			for j := range 8 {
				al.Tracks = append(al.Tracks, fmt.Sprint(n, " song ", i, j))
			}
			out = append(out, al)
		}
	}
	return out
}

func TestRadio(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var asked atomic.Int32
	lb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(r.URL.Path, "similar-artists") {
			asked.Add(1)
			if !strings.Contains(string(b), "mb-Seed") || strings.Contains(string(b), "song") {
				t.Errorf("sent %s", b)
			}
			fmt.Fprint(w, `[{"artist_mbid":"x","name":"Outside","score":90},{"artist_mbid":"y","name":"Not Mine","score":80}]`)
			return
		}
		fmt.Fprint(w, `[{"artist_mbid":"x","total_user_count":5000},{"artist_mbid":"y","total_user_count":5000}]`)
	}))
	defer lb.Close()
	near := []string{"Near 1", "Near 2", "Near 3", "Near 4", "Near 5", "Near 6"}
	srv := subsonictest.New(t, time.Minute, artists(append([]string{"Seed", "Outside", "Alien", "Friend"}, near...)...)...)
	srv.SetSimilar("Seed", append([]string{"Not There"}, near...)...)
	srv.SetSimilar("Near 1", "Friend") // asked for, as there are few
	o := withServer(t, srv)
	o.ListenBrainz = listenbrainz.At(lb.URL, lb.URL, "test")
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	c.MixAhead, c.MixBatch = 10, 15
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	s := startHome(t, 130, 30, o)
	s.sees("Rediscover")
	s.press("3")
	s.sees("10 artists")
	s.press("G")
	s.press("R")
	s.sees("Playing · radio like Seed", "Radio like Seed, with 8 similar artists of yours")
	s.press("6")
	s.sees("16 tracks", "more will follow")
	s.press("G", "enter")
	s.sees("31 tracks")
	if n := asked.Load(); n != 1 {
		t.Errorf("ListenBrainz was asked %d times", n)
	}

	// It goes on after a new start, and asks again for that.
	// The end of the queue may come before the albums are known.
	s.quit()
	release := srv.HoldLists()
	s = startHome(t, 130, 30, o)
	s.press("6")
	s.sees("31 tracks", "more will follow")
	s.press("G", "enter")
	s.sees("Playing")
	s.runs(1)
	release()
	s.sees("46 tracks", "radio like Seed")
	// More ahead come at once, and the settings are kept.
	s.press("s", "down", "down")
	s.sees("‹ Keep at least 10 tracks ahead ›", "‹ Add 15 tracks at a time ›")
	s.press("right")
	s.sees("‹ Keep at least 25 tracks ahead ›")
	s.press("down", "left")
	s.sees("‹ Add 10 tracks at a time ›")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.MixAhead == 25 && c.MixBatch == 10 })
	s.press("esc")
	s.sees("61 tracks")
	s.quit()
	b, err := os.ReadFile(o.QueuePath)
	if err != nil {
		t.Fatal(err)
	}
	var kept player.Saved
	if err := json.Unmarshal(b, &kept); err != nil {
		t.Fatal(err)
	}
	seen, last := map[string]bool{}, map[string]int{}
	for i, x := range kept.Queue {
		if x.Artist == "Alien" {
			t.Error("not similar")
		}
		if i == 0 && x.Artist != "Seed" {
			t.Errorf("starts with %s", x.Artist)
		}
		if at, ok := last[x.Artist]; ok && i-at <= 5 {
			t.Errorf("%s returns after %d tracks", x.Artist, i-at)
		}
		if seen[x.Key()] {
			t.Errorf("%s comes twice", x.Title)
		}
		last[x.Artist], seen[x.Key()] = i, true
	}
	if len(last) < 7 {
		t.Errorf("only %v", last)
	}
}

// Radio from what plays keeps playing it, works without ListenBrainz, and says
// what is wrong.
func TestRadioLikeThis(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, artists("Alone", "Seed", "Near 1", "Near 2")...)
	srv.SetSimilar("Seed", "Near 1", "Near 2")
	lb := httptest.NewServer(http.NotFoundHandler())
	defer lb.Close()
	o := withServer(t, srv, folder(t, time.Minute, subsonictest.Album{Title: "Demo", Artist: "Unknown", Tracks: []string{"Take"}}))
	o.ListenBrainz = listenbrainz.At(lb.URL, lb.URL, "test")
	s := start(t, 130, 34, o)
	s.sees("13 albums")
	s.press("/", "s", "e", "e", "d", "enter")
	s.sees("Seed song 0 0")
	s.press("right", "down", "enter")
	s.sees("Playing · 2 of 8")
	s.press("a") // stays next
	starts := srv.Count("Seed0-2")
	s.press("R")
	s.sees("radio like Seed", "with 2 similar artists of yours; ListenBrainz didn't answer")
	s.press("6")
	s.sees("Up next", "53 tracks")
	if n := srv.Count("Seed0-2"); n != starts {
		t.Errorf("the track started again: %d, %d", starts, n)
	}
	s.press("2", "/", "a", "l", "o", "n", "e", "enter")
	s.sees("Alone song")
	s.press("R")
	s.sees("You have nothing by artists known to be similar to Alone")
	s.press("/", "backspace", "backspace", "backspace", "backspace", "backspace", "d", "e", "m", "o", "enter")
	s.sees("Take")
	s.press("R")
	s.sees("The radio can't go on: no server here knows Unknown")
}
