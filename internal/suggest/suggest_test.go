package suggest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/listenbrainz"
)

func names[T any](xs []T, name func(T) string) string {
	var out []string
	for _, x := range xs {
		out = append(out, name(x))
	}
	return strings.Join(out, " ")
}

func artists(xs []Suggestion) string { return names(xs, func(s Suggestion) string { return s.Name }) }

func data() Data {
	d := Data{
		Lately: []Seed{
			{Name: "L1", Plays: 100, Weight: 100, Similar: [][]string{{"both", "famous", "rare", "owned", "known", "lonely"}}},
			{Name: "L2", Plays: 50, Weight: 50, Similar: [][]string{{"famous", "rare", "owned", "known"}, {"metal"}}},
		},
		Past: []Seed{
			{Name: "P1", Plays: 900, Weight: 900, Similar: [][]string{{"old", "both", "metal"}}},
			{Name: "P2", Plays: 400, Weight: 400, Similar: [][]string{{"old"}}},
		},
		Plays: map[string]int{"known": 6, "both": 5}, Owned: map[string]bool{"owned": true},
		Liked: map[string]int{"id-l1": 100}, Titles: map[string]bool{titleKey("L1", "Have It"): true},
		Artists: map[string]Artist{},
	}
	for k, n := range map[string]int{"both": 30_000, "famous": 300_000, "rare": 3_000, "owned": 30_000, "known": 30_000, "lonely": 30_000, "old": 30_000, "metal": 30_000} {
		d.Artists[k] = Artist{Name: k, ID: "id-" + k, Listeners: n}
	}
	a := d.Artists["metal"]
	a.Genres = []string{"Death Metal"}
	d.Artists["metal"] = a
	return d
}

func TestNewLeavesOutWhatIsKnown(t *testing.T) {
	got := " " + artists(data().New(Settings{Taste: 3, Fame: 3, Count: 10})) + " "
	for _, k := range []string{"owned", "known", "lonely"} {
		if strings.Contains(got, " "+k+" ") {
			t.Errorf("%s in%s", k, got)
		}
	}
	for _, k := range []string{"both", "famous", "old"} {
		if !strings.Contains(got, " "+k+" ") {
			t.Errorf("no %s in%s", k, got)
		}
	}
}

func TestDials(t *testing.T) {
	d := data()
	first := func(taste, fame int) string { return d.New(Settings{Taste: taste, Fame: fame, Count: 10})[0].Name }
	if g := first(1, 1); g != "famous" {
		t.Errorf("famous: %s", g)
	}
	if g := first(1, 5); g != "rare" {
		t.Errorf("rare: %s", g)
	}
	if g := first(5, 3); g != "old" {
		t.Errorf("past: %s", g)
	}
	if g := artists(d.New(Settings{Taste: 1, Fame: 3, Count: 10})); strings.Contains(g, "old") {
		t.Errorf("only lately has %s", g)
	}
}

func TestWithoutGenres(t *testing.T) {
	d := data()
	if g := artists(d.New(Settings{Taste: 3, Fame: 3, Count: 10, Without: []string{""}})); !strings.Contains(g, "metal") {
		t.Errorf("nothing left out: %s", g)
	}
	if g := artists(d.New(Settings{Taste: 3, Fame: 3, Count: 10, Without: []string{"METAL"}})); strings.Contains(g, "metal") {
		t.Errorf("metal in %s", g)
	}
}

func TestReasonsAndLeads(t *testing.T) {
	d := Data{Artists: map[string]Artist{}, Lately: []Seed{{Name: "Loud", Plays: 100, Weight: 100, Similar: [][]string{{}}}, {Name: "Quiet", Plays: 4, Similar: [][]string{{}}}}}
	for i := range 5 {
		k := fmt.Sprint("x", i)
		d.Artists[k] = Artist{Name: k}
		for s := range d.Lately {
			d.Lately[s].Similar[0] = append(d.Lately[s].Similar[0], k)
		}
	}
	got := d.New(Default)
	if len(got) != perLead {
		t.Fatalf("%d led by the same artist", len(got))
	}
	if b := got[0].Because; len(b) != 2 || b[0] != (Reason{"Loud", 100, true}) || b[1].Name != "Quiet" {
		t.Errorf("%+v", b)
	}
}

func TestNothingToGoOn(t *testing.T) {
	if got := (Data{}).New(Default); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestFresh(t *testing.T) {
	d := data()
	rel := func(id, artist, title, date, kind, second string) listenbrainz.Release {
		return listenbrainz.Release{ID: title, Title: title, Artist: artist, ArtistIDs: []string{id}, Date: date, Kind: kind, Secondary: second}
	}
	d.Releases = []listenbrainz.Release{
		rel("id-l1", "L1", "Mine", "2020-05-01", "Album", ""),
		rel("id-l1", "L1", "Have it!", "2020-05-01", "Album", ""),
		rel("id-l1", "L1", "Live", "2020-05-01", "Album", "Live"),
		rel("id-l1", "L1", "One", "2020-05-01", "Single", ""),
		rel("id-l1", "L1", "Mine (10th Anniversary Edition)", "2020-05-01", "Album", ""),
		rel("id-l1", "L1", "Early", "2020-03-01", "Album", ""),
		rel("id-l1", "L1", "Soon", "2020-06-20", "EP", ""),
		rel("id-both", "both", "Theirs", "2020-05-02", "Album", ""),
		rel("id-lonely", "lonely", "Noise", "2020-05-02", "Album", ""),
		rel("id-other", "Other", "Unrelated", "2020-05-02", "Album", ""),
	}
	now := time.Date(2020, 6, 1, 0, 0, 0, 0, time.UTC)
	title := func(r Release) string { return r.Title }
	show := func(k Kinds) string {
		f := d.Fresh(Default, k)
		return names(f.Liked, title) + "|" + names(f.Similar, title) + "|" + names(f.Reissues, title)
	}
	k := Kinds{From: now.AddDate(0, 0, -60), To: now, Similar: true}
	if g := show(k); g != "Mine|Theirs|Mine (10th Anniversary Edition)" {
		t.Error(g)
	}
	k.Similar, k.Singles, k.To = false, true, now.AddDate(0, 0, 60)
	if g := show(k); g != "Soon Mine One||Mine (10th Anniversary Edition)" {
		t.Error(g)
	}
}

func TestOldMusicAndSeasons(t *testing.T) {
	for s, want := range map[string]bool{"X (Deluxe Edition)": true, "X (2020 Remaster)": true, "Demos 1999–2003": true, "Best of X": true,
		"1984": false, "Remastering the Art": false, "Bonusland": false} {
		if oldMusic.MatchString(s) != want {
			t.Errorf("old music %q", s)
		}
	}
	for s, want := range map[string]bool{"A Christmas Gift": true, "Noël": true, "Weihnachtslieder": true, "Noelle": false, "Summer": false} {
		if seasonal.MatchString(s) != want {
			t.Errorf("season %q", s)
		}
	}
}

func TestRecentPlaysWeighMore(t *testing.T) {
	names := map[string]string{"old": "old", "new": "new"}
	got := most(map[string]int{"old": 30, "new": 20}, map[string]float64{"old": 5, "new": 18}, names)
	if got[0].Name != "new" || got[0].Plays != 20 || got[0].Weight != 18 {
		t.Errorf("%+v", got)
	}
	if got = most(map[string]int{"old": 30, "new": 20}, nil, names); got[0].Name != "old" || got[0].Weight != 30 {
		t.Errorf("without weights: %+v", got)
	}
}
