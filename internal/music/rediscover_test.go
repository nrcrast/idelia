package music

import (
	"fmt"
	"testing"
	"time"
)

func TestRediscover(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	al := func(id string, plays, played, added int) Album {
		a := Album{ID: id, Title: id, Artist: "Artist " + id, Tracks: 10, Plays: plays, Added: ago(added)}
		if plays > 0 {
			a.Played = ago(played)
		}
		return a
	}
	as := []Album{al("lately", 50, 5, 300), al("once", 1, 200, 300), al("new", 0, 0, 3), al("mine", 0, 0, 300)}
	single := al("single", 0, 0, 300)
	single.Tracks = 1
	as = append(as, single)
	good := map[string]bool{}
	for i := range 20 {
		f, n := al(fmt.Sprint("forgotten", i), 20, 100+i, 300), al(fmt.Sprint("never", i), 0, 0, 100+i)
		if i < 5 {
			f.Artist = "Same" // the same for all five
		}
		as = append(as, f, n)
		good[f.ID], good[n.ID] = true, true
	}
	counted := func(a Album) bool { return a.ID != "mine" }
	got := Rediscover(as, 8, now, counted)
	if len(got) != 8 {
		t.Fatalf("%d albums", len(got))
	}
	artists := map[string]bool{}
	for i, a := range got {
		if !good[a.ID] || artists[a.Artist] || (a.Plays == 0) != (i%2 == 1) {
			t.Errorf("%d: %+v", i, a)
		}
		artists[a.Artist] = true
	}
	if again := Rediscover(as, 8, now.Add(time.Hour), counted); fmt.Sprint(again) != fmt.Sprint(got) {
		t.Error("others on the same day")
	}
	if next := Rediscover(as, 8, now.AddDate(0, 0, 1), counted); fmt.Sprint(next) == fmt.Sprint(got) {
		t.Error("the same on the next day")
	}
	if few := Rediscover(as[len(as)-1:], 8, now, counted); len(few) != 1 {
		t.Errorf("one album left: %v", few)
	}
	if none := Rediscover(nil, 8, now, counted); len(none) != 0 {
		t.Error(none)
	}
}
