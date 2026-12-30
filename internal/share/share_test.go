package share

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

var now = time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)

func wish(do, artist string, at time.Duration) Change {
	return Change{ID: newID(), At: now.Add(at), Do: do, Wish: &suggest.Wish{Artist: artist, Album: "Debut"}}
}

func (s State) artists() (out []string) {
	for _, w := range s.Shared().Reactions.Wishes {
		out = append(out, w.Artist)
	}
	return out
}

func TestEveryOrderEndsTheSame(t *testing.T) {
	st := music.Station{Genre: "Jazz", From: 1950}
	cs := []Change{
		wish(Wish, "Alpha", -9*time.Hour), wish(Unwish, "ALPHA", -8*time.Hour), wish(Wish, "Alpha", -7*time.Hour),
		wish(Wish, "Beta", -6*time.Hour), wish(Unwish, "Beta", -5*time.Hour),
		wish(Wish, "Carol", -4*time.Hour), wish(Unwish, "Carol", -4*time.Hour), // at once
		{ID: "a", At: now, Do: Hide, Name: "dan"}, {ID: "b", At: now.Add(time.Minute), Do: Unhide, Name: "dan"},
		{ID: "c", At: now, Do: Know, Name: "dan"}, {ID: "d", At: now, Do: Skip, Name: "r1"},
		{ID: "e", At: now, Do: Station, Station: &st},
		{ID: "f", At: now, Do: Setting, Suggestions: &config.Suggestions{Taste: 1}},
		{ID: "g", At: now.Add(time.Second), Do: Setting, Suggestions: &config.Suggestions{Taste: 5}},
	}
	var want []byte
	for round := range 500 {
		mixed := append(slices.Clone(cs), cs[:round%len(cs)]...) // some twice
		rand.Shuffle(len(mixed), func(i, j int) { mixed[i], mixed[j] = mixed[j], mixed[i] })
		s := State{}
		for _, c := range mixed {
			if known, _ := s.Apply(c, now); !known {
				t.Fatalf("not known: %+v", c)
			}
		}
		got, _ := json.Marshal(s.Shared())
		if want == nil {
			want = got
			x := s.Shared()
			if a := s.artists(); a[len(a)-1] != "Alpha" || slices.Contains(a, "Beta") || len(x.Reactions.No) != 0 || len(x.Reactions.Known) != 1 ||
				len(x.Reactions.Releases) != 1 || len(x.Stations) != 1 || x.Suggestions.Taste != 5 {
				t.Fatalf("%s", got)
			}
		}
		if string(got) != string(want) {
			t.Fatalf("%s\n%s", got, want)
		}
	}
}

func TestApply(t *testing.T) {
	s := State{}
	s.Apply(wish(Unwish, "Alpha", 0), now)
	if _, changed := s.Apply(wish(Wish, "Alpha", -24*time.Hour), now); changed || len(s.artists()) != 0 {
		t.Error("an old wish came back")
	}
	for _, c := range []Change{{}, {Do: "dance"}, {Do: Wish}, {Do: Hide}, {Do: Setting}, {Do: Station, Station: &music.Station{}}} {
		if known, _ := s.Apply(c, now); known {
			t.Errorf("known: %+v", c)
		}
	}
	// A clock that is ahead doesn't win for long.
	s.Apply(wish(Wish, "Beta", 1000*time.Hour), now)
	if _, changed := s.Apply(wish(Unwish, "Beta", time.Minute), now.Add(time.Minute)); !changed {
		t.Error("the clock that is ahead won")
	}
	s.Prune(now.Add(300 * 24 * time.Hour))
	if len(s) != 2 {
		t.Errorf("%v", s)
	}
	s.Prune(now.Add(400 * 24 * time.Hour))
	if len(s) != 0 {
		t.Errorf("%v", s)
	}
}

func many(artists ...string) (x Shared) {
	for _, a := range artists {
		x.Reactions.Wishes = append(x.Reactions.Wishes, suggest.Wish{Artist: a})
	}
	return x
}

func TestJoining(t *testing.T) {
	s := State{}
	first := many("1", "2", "3", "4", "5", "6")
	first.Suggestions = &config.Suggestions{Taste: 2, HandOver: []string{"mine"}}
	for _, c := range first.Changes(Shared{}, time.Time{}) {
		s.Apply(c, now)
	}
	if got := s.artists(); !slices.Equal(got, []string{"1", "2", "3", "4", "5", "6"}) {
		t.Errorf("order: %v", got)
	}
	s.Apply(Change{ID: "x", At: now, Do: Unwish, Wish: &suggest.Wish{Artist: "9"}}, now)
	second := many("6", "7", "8", "9")
	second.Suggestions = &config.Suggestions{Taste: 4}
	for _, c := range second.Changes(Shared{}, time.Time{}) {
		s.Apply(c, now)
	}
	if x := s.Shared(); len(x.Reactions.Wishes) != 8 || x.Suggestions.Taste != 2 || x.Suggestions.HandOver != nil { // 9 was taken off
		t.Errorf("%+v", x)
	}
}

func TestChangesAndBack(t *testing.T) {
	was := many("1", "2", "3")
	was.Reactions.No, was.Stations = []string{"a"}, []music.Station{{Like: "One"}}
	was.Suggestions = &config.Suggestions{Taste: 1}
	x := many("4", "1", "3")
	x.Reactions.Known, x.Reactions.Releases = []string{"b"}, []string{"r"}
	x.Stations = []music.Station{{Genre: "Rock"}, {Like: "One"}}
	x.Suggestions = &config.Suggestions{Taste: 1, Singles: true}
	cs := x.Changes(was, now)
	if len(cs) != 7 { // unwish 2, unhide a, wish 4, know b, skip r, a station, settings
		t.Errorf("%d: %+v", len(cs), cs)
	}
	got := was.With(cs)
	if !reflect.DeepEqual(got, x) {
		t.Errorf("%+v\n%+v", got, x)
	}
	if cs := x.Changes(x, now); len(cs) != 0 {
		t.Errorf("%+v", cs)
	}
}
