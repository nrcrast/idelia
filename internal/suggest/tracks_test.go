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
		{nil, nil},
	} {
		got := pick(c.in)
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
