package radio

import (
	"fmt"
	"slices"
	"testing"
)

func TestArtists(t *testing.T) {
	has := func(k string) bool { return k != "nobody has" }
	as := Artists("The Seed", Lists{Server: []string{"Close", "Nobody Has", "Both", "the seed"}, ListenBrainz: []string{"Famous", "Both", "Loose"}}, has)
	var keys []string
	total := 0.0
	for _, a := range as {
		keys = append(keys, a.Key)
		total += a.Weight
	}
	if got := fmt.Sprint(keys); got != "[seed close both famous loose]" && got != "[the seed close both famous loose]" {
		t.Error(got)
	}
	if share := as[0].Weight / total; share < 0.12 || share > 0.13 {
		t.Errorf("the first artist gets %.2f of the tracks", share)
	}
	if as := Artists("Alone", Lists{}, has); len(as) != 1 || Next(as, []string{"alone"}) != "alone" {
		t.Errorf("%v", as)
	}
	if got := Next(nil, nil); got != "" {
		t.Error(got)
	}
}

func TestNext(t *testing.T) {
	var as []Artist
	for i := range 12 {
		as = append(as, Artist{fmt.Sprint(i), float64(12 - i)})
	}
	var played []string
	n := map[string]int{}
	for range 5000 {
		k := Next(as, played)
		if slices.Contains(played[max(len(played)-5, 0):], k) {
			t.Fatalf("%s returns after %v", k, played[max(len(played)-5, 0):])
		}
		played = append(played, k)
		n[k]++
	}
	if len(n) != 12 || n["0"] < 2*n["11"] {
		t.Errorf("%v", n)
	}
	// Two can only alternate.
	if got := Next(as[:2], []string{"0", "1", "0"}); got != "1" {
		t.Error(got)
	}
}
