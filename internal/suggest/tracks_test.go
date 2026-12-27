package suggest

import (
	"context"
	"errors"
	"testing"

	"github.com/nrcrast/idelia/internal/listenbrainz"
)

func TestTracksOneEachThenSeconds(t *testing.T) {
	d := data()
	find := func(_ context.Context, id string) ([]listenbrainz.Track, error) {
		if id == "id-old" {
			return nil, nil
		}
		return []listenbrainz.Track{{Title: "Hit (live)"}, {Title: "Hit"}, {Title: "HIT!"}, {Title: "Next"}, {Title: "Third"}}, nil
	}
	ts, err := d.Tracks(context.Background(), Settings{Taste: 3, Fame: 3, Count: 5}, find)
	if err != nil || len(ts) != 5 {
		t.Fatalf("%d %v", len(ts), err)
	}
	seen := map[string]bool{}
	for i, x := range ts {
		want := "Hit"
		if i >= 3 { // two thirds are artists of their own
			want = "Next"
		}
		if x.Title != want || x.Artist == "old" || seen[x.Artist+x.Title] || len(x.Because) == 0 {
			t.Errorf("%d: %+v", i, x)
		}
		seen[x.Artist+x.Title] = true
	}
	d = data()
	if _, err := d.Tracks(context.Background(), Default, func(context.Context, string) ([]listenbrainz.Track, error) { return nil, errors.New("busy") }); err == nil {
		t.Error("no error")
	}
}

func TestNoSongTwice(t *testing.T) {
	find := func(context.Context, string) ([]listenbrainz.Track, error) {
		return []listenbrainz.Track{{Title: "Hit - 2009 Remaster"}, {Title: "Next"}, {Title: "Third"}}, nil
	}
	s := Settings{Taste: 3, Fame: 3, Count: 5, Given: map[string]bool{}}
	d := data()
	for round, want := range []int{5, 1} {
		ts, err := d.Tracks(context.Background(), s, find)
		if err != nil || len(ts) < want {
			t.Fatalf("round %d: %d %v", round, len(ts), err)
		}
		for _, x := range ts {
			if s.Given[SongKey(x.Artist, x.Title)] {
				t.Errorf("again: %s – %s", x.Artist, x.Title)
			}
		}
		for _, x := range ts {
			s.Given[SongKey(x.Artist, x.Title)] = true
		}
	}
	if !s.Given[SongKey(d.New(s)[0].Name, "Hit (live)")] {
		t.Error("another version is the same song")
	}
}

func TestPick(t *testing.T) {
	ts := func(titles ...string) (out []listenbrainz.Track) {
		for _, x := range titles {
			out = append(out, listenbrainz.Track{Title: x})
		}
		return out
	}
	for _, c := range []struct{ in, want []listenbrainz.Track }{
		{ts("A - Live at Home", "Live Forever", "B (Remix)", "C (Part 2)"), ts("Live Forever", "C (Part 2)")},
		{ts("A (demo)"), ts("A (demo)")}, // better than nothing
		{ts("Old", "A", "A (2011 Remaster)", "B"), ts("A", "B")},
		{ts("Old", "A (live)"), nil}, // the usual ones are used up
		{nil, nil},
	} {
		got := pick(c.in, func(t string) bool { return t == "Old" })
		if len(got) != len(c.want) {
			t.Errorf("%v: %v", c.in, got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: %v", c.in, got)
			}
		}
	}
}
