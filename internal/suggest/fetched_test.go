package suggest

import (
	"strings"
	"testing"
)

func TestFetched(t *testing.T) {
	t.Parallel()
	all := Furthest(map[string][]Fetched{
		"one": {{Artist: "Beyoncé", Album: "Lemonade!", State: NotFound, Why: "nobody has it"}, {Artist: "A", Title: "T", Album: "X", State: Waiting}},
		"two": {{Artist: "beyonce", Album: "Lemonade", State: Downloading}, {Artist: "A", State: Searching}, {Artist: "Rubbish", Album: "Nobody asked for", State: Waiting}},
	}, []Track{{Artist: "A", Title: "T"}}, []Wish{{Artist: "Beyoncé", Album: "Lemonade"}, {Artist: "A"}})
	p := NewProgress(all)
	if f, ok := p.Wish("Beyonce", "LEMONADE"); len(all) != 3 || !ok || f.State != Downloading {
		t.Errorf("%+v", all)
	}
	if f, ok := p.Track("a", "t"); !ok || f.State != Waiting {
		t.Error("the track: ", f)
	}
	if f, ok := p.Wish("A", ""); !ok || f.State != Searching {
		t.Error("anything by them: ", f)
	}
	if _, ok := p.Track("A", ""); ok {
		t.Error("no title")
	}
	if _, ok := p.Wish("A", "X"); ok {
		t.Error("a track isn't its album")
	}
	if s := (Fetched{State: NotFound}).Says(); s != "not found" {
		t.Error(s)
	}
	long := []Fetched{{Artist: "A", State: Waiting, Why: strings.Repeat("é", 1000)}}
	if err := CheckFetched(long); err != nil || len([]rune(long[0].Why)) != mostWords {
		t.Error(err, len(long[0].Why))
	}
}
