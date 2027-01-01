package plex_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plextest"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func ids(ts []music.Track) (out []string) {
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func keys(ns ...int) (out []string) {
	for _, n := range ns {
		out = append(out, plextest.TrackKey(0, n))
	}
	return out
}

func TestPlaylists(t *testing.T) {
	s := plextest.New(t, time.Minute, album("One", "Ann", "a", "b", "c", "d", "e"))
	gone := []string{plextest.TrackKey(0, 1), "999999", plextest.TrackKey(0, 2), plextest.TrackKey(0, 1)}
	s.SetPlaylists(plextest.Playlist{ID: "77", Name: "Mine", Tracks: gone}, plextest.Playlist{ID: "78", Name: "Rules", Smart: true, Tracks: keys(1)})
	l, _, _, _ := signedIn(t, s)
	ps, err := l.Playlists(ctx)
	if err != nil || len(ps) != 2 || ps[0].ID != "77" || ps[0].Name != "Mine" || ps[0].Tracks != 4 || ps[0].Length != 4*time.Minute || ps[0].ReadOnly || !ps[1].ReadOnly || ps[0].Library != "Plex" {
		t.Fatalf("%+v %v", ps, err)
	}
	has := func(id string, want ...string) {
		t.Helper()
		if got := s.Playlist(id); !slices.Equal(got, want) {
			t.Errorf("there is %q, want %q", got, want)
		}
	}
	was := keys(1, 2, 1) // the same one twice
	if ts, err := l.PlaylistTracks(ctx, "77"); err != nil || !slices.Equal(ids(ts), was) {
		t.Errorf("%q %v", ids(ts), err)
	}
	// Someone else's change, and losing more than the user knows of.
	for _, err := range []error{l.ReplacePlaylist(ctx, "77", was[1:], was, 1), l.ReplacePlaylist(ctx, "77", was, nil, 0)} {
		if !errors.Is(err, music.ErrChanged) {
			t.Error(err)
		}
	}
	has("77", append([]string{"Mine"}, gone...)...)
	if err := l.ReplacePlaylist(ctx, "77", was, keys(3, 1, 1), 1); err != nil {
		t.Error(err)
	}
	hidden := []string{plextest.TrackKey(0, 3), plextest.TrackKey(0, 1), "999999", plextest.TrackKey(0, 1)}
	has("77", append([]string{"Mine"}, hidden...)...)
	if err := errors.Join(l.AddToPlaylist(ctx, "77", keys(5, 4)), l.RenamePlaylist(ctx, "77", "Yours & mine")); err != nil {
		t.Error(err)
	}
	has("77", append([]string{"Yours & mine"}, append(hidden, keys(5, 4)...)...)...)
	if err := l.ReplacePlaylist(ctx, "77", keys(3, 1, 1, 5, 4), nil, 1); err != nil {
		t.Error(err)
	}
	has("77", "Yours & mine")
	if err := l.ReplacePlaylist(ctx, "78", keys(1), keys(2), 0); !errors.Is(err, music.ErrChanged) {
		t.Errorf("a smart one: %v", err)
	}
	if err := errors.Join(l.CreatePlaylist(ctx, "Empty", nil), l.DeletePlaylist(ctx, "77")); err != nil {
		t.Error(err)
	}
	has("Empty", "Empty")
	s.SetPlaylists(plextest.Playlist{ID: "79", Name: "Once", Tracks: keys(1, 2)}, plextest.Playlist{ID: "78", Name: "Rules", Smart: true})
	if err := l.ReplacePlaylist(ctx, "79", keys(1, 2), keys(1, 2, 1), 0); err == nil || !strings.Contains(err.Error(), "only once") {
		t.Errorf("a track twice: %v", err)
	}
	has("79", append([]string{"Once"}, keys(1, 2)...)...)
	has("77")
	for _, bad := range []string{"", "1/../2", "1,2"} {
		if l.DeletePlaylist(ctx, bad) == nil || l.AddToPlaylist(ctx, "78", []string{bad}) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestLongPlaylist(t *testing.T) {
	a := album("One", "Ann")
	var all []string
	for i := range 900 {
		a.Tracks, all = append(a.Tracks, fmt.Sprint(i)), append(all, plextest.TrackKey(0, i+1))
	}
	s := plextest.New(t, time.Minute, a)
	l, _, _, _ := signedIn(t, s)
	if err := l.CreatePlaylist(ctx, "Long", all); err != nil {
		t.Fatal(err)
	}
	ps, err := l.Playlists(ctx)
	if err != nil || len(ps) != 1 || ps[0].Tracks != 900 {
		t.Fatal(ps, err)
	}
	// Moving one track is one call, in either direction.
	for _, to := range [][]string{append(slices.Clone(all[1:]), all[0]), all} {
		was := len(s.Calls("PUT /playlists"))
		now, _ := l.PlaylistTracks(ctx, ps[0].ID)
		if err := l.ReplacePlaylist(ctx, ps[0].ID, ids(now), to, 0); err != nil {
			t.Fatal(err)
		}
		if got := s.Playlist("Long")[1:]; !slices.Equal(got, to) {
			t.Error("the order is wrong")
		}
		if n := len(s.Calls("PUT /playlists")) - was; n != 1 {
			t.Errorf("%d calls to move one track", n)
		}
	}
}

// Any list can become any other.
func TestReplaceAnyPlaylist(t *testing.T) {
	s := plextest.New(t, time.Minute, album("One", "Ann", "a", "b", "c", "d", "e", "f", "g", "h"))
	l, _, _, _ := signedIn(t, s)
	some := func() (out []string) {
		for _, n := range rand.Perm(8)[:rand.IntN(9)] {
			out = append(out, keys(n+1)...)
		}
		return out
	}
	for range 200 {
		was, now := some(), some()
		s.SetPlaylists(plextest.Playlist{ID: "77", Name: "x", Tracks: slices.Clone(was)})
		if err := l.ReplacePlaylist(ctx, "77", was, now, 0); err != nil {
			t.Fatalf("%q to %q: %v", was, now, err)
		}
		if got := s.Playlist("77")[1:]; !slices.Equal(got, now) {
			t.Fatalf("%q to %q gave %q", was, now, got)
		}
	}
}

func TestSimilar(t *testing.T) {
	s := plextest.New(t, time.Second, album("One", "Ann", "a"), album("Two", "Ánn", "b"), album("Three", "Ánn", "c"), album("Four", "Bo", "d"))
	s.SetSimilar("Ánn", "Bo", "Not there\x1b[2J")
	l, _, _, _ := signedIn(t, s)
	as, err := l.ArtistIDs(ctx)
	if err != nil || len(as) != 2 || as["ann"] != plextest.ArtistKey(1) { // the one with more albums
		t.Fatal(as, err)
	}
	mbid, names, err := l.ArtistInfo(ctx, as["ann"])
	if err != nil || mbid != "mb-Ánn" || !slices.Equal(names, []string{"Bo", "Not there[2J"}) {
		t.Error(mbid, names, err)
	}
	if names, err := l.SimilarArtists(ctx, as["bo"]); err != nil || len(names) != 0 {
		t.Error(names, err)
	}
}

func TestRandom(t *testing.T) {
	var as []plextest.Album
	for i := range 100 {
		a := album(fmt.Sprint(i), "Ann", "a", "b", "c")
		if i%10 == 0 {
			a.Folder = "Small"
		}
		as = append(as, a)
	}
	s := plextest.New(t, time.Second, as...)
	l, _, _, _ := signedIn(t, s)
	small, seen := 0, map[string]bool{}
	for range 10 {
		ts, err := l.Random(ctx, 100)
		if err != nil || len(ts) != 100 {
			t.Fatal(len(ts), err)
		}
		one := map[string]bool{}
		for _, x := range ts {
			if one[x.ID] {
				t.Fatal("the same track twice")
			}
			one[x.ID], seen[x.ID] = true, true
			if x.AlbumID == "1000" || strings.HasSuffix(x.AlbumID, "1000") {
				small++
			}
		}
	}
	if small < 50 || small > 160 || len(seen) < 280 { // about 100 of 1,000, and nearly all 300
		t.Errorf("%d from the small library; %d different ones", small, len(seen))
	}
	if ts, err := l.In("Small").Random(ctx, 100); err != nil || len(ts) != 30 {
		t.Error(len(ts), err)
	}
}

func TestLyrics(t *testing.T) {
	timed, plain := album("One", "Ann", "a", "b"), album("Two", "Ann", "c")
	timed.Lyrics = []subsonictest.Line{{At: 0, Text: "Begin"}, {At: 1500 * time.Millisecond, Text: "Soon\x1b[2J"}}
	plain.Lyrics, plain.Untimed = []subsonictest.Line{{Text: "Words"}}, true
	s := plextest.New(t, time.Second, timed, plain)
	l, _, _, _ := signedIn(t, s)
	w, err := l.Lyrics(ctx, music.Track{ID: plextest.TrackKey(0, 1)})
	if err != nil || w == nil || !w.Timed || len(w.Lines) != 2 || w.Lines[1].At != 1500*time.Millisecond || w.Lines[1].Text != "Soon[2J" {
		t.Errorf("%+v %v", w, err)
	}
	if w, err := l.Lyrics(ctx, music.Track{ID: plextest.TrackKey(1, 1)}); err != nil || w == nil || w.Timed || w.Lines[0].Text != "Words" {
		t.Errorf("%+v %v", w, err)
	}
	for _, id := range []string{plextest.TrackKey(0, 2), "999999"} {
		if w, err := l.Lyrics(ctx, music.Track{ID: id}); err != nil || w != nil {
			t.Errorf("%+v %v", w, err)
		}
	}
	s.SetWordless(true)
	if w, err := l.Lyrics(ctx, music.Track{ID: plextest.TrackKey(0, 1)}); w != nil || err == nil || !strings.Contains(err.Error(), "can't load") {
		t.Errorf("listed, but not there: %+v %v", w, err)
	}
	if w, err := l.Lyrics(ctx, music.Track{ID: plextest.TrackKey(0, 2)}); w != nil || err != nil {
		t.Errorf("not listed: %+v %v", w, err)
	}
}

func TestScan(t *testing.T) {
	x := album("Two", "Ann", "b")
	x.Folder = "More"
	s := plextest.New(t, time.Second, album("One", "Ann", "a"), x)
	l, _, _, _ := signedIn(t, s)
	before, err := l.LastScan(ctx)
	if err != nil || before == "" {
		t.Fatal(before, err)
	}
	if again, _ := l.LastScan(ctx); again != before {
		t.Error("it changes without a scan")
	}
	if err := l.In("More").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.Calls("POST /library"); !slices.Equal(got, []string{"POST /library/sections/4/refresh"}) {
		t.Errorf("%q", got)
	}
	if after, err := l.LastScan(ctx); err != nil || after == before || after == "" {
		t.Error(after, err)
	}
}
