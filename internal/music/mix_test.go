package music

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fake struct {
	name  string
	local bool
	asked int
	// answer by album ID: "flac", "mp3", "mixed", "empty", "error", "hang"
	answer map[string]string
}

func (f *fake) Name() string                                    { return f.name }
func (f *fake) Local() bool                                     { return f.local }
func (f *fake) Albums(context.Context, func([]Album)) error     { return nil }
func (f *fake) Search(context.Context, string) ([]Track, error) { return nil, nil }
func (f *fake) Source(Track) (string, error)                    { return "", nil }
func (f *fake) Check(context.Context) error                     { return nil }
func (f *fake) Tracks(ctx context.Context, id string) ([]Track, error) {
	f.asked++
	lossless := false
	switch f.answer[id] {
	case "empty":
		return nil, nil
	case "error":
		return nil, errors.New("broken")
	case "hang":
		<-ctx.Done()
		return nil, ctx.Err()
	case "mixed":
		return []Track{{Lossless: true}, {}}, nil
	case "flac":
		lossless = true
	}
	return []Track{{ID: f.name + id, Lossless: lossless}}, nil
}

func TestPick(t *testing.T) {
	for _, c := range []struct {
		local, server string
		prefer        Prefer
		want          int
	}{
		{"mp3", "flac", "", 1}, // better on the server
		{"mp3", "flac", "nonsense", 1},
		{"mp3", "mp3", "", 0},
		{"flac", "flac", "", 0},
		{"flac", "mp3", "", 0},
		{"mixed", "flac", "", 1},
		{"mp3", "mixed", "", 0},
		{"mp3", "flac", PreferLocal, 0},
		{"error", "mp3", PreferLocal, 1},
		{"flac", "mp3", PreferServer, 1},
		{"flac", "error", PreferServer, 0},
		{"mp3", "empty", PreferServer, 0},
		{"mp3", "error", "", 0},
	} {
		l := &fake{name: "L", local: true, answer: map[string]string{"1": c.local}}
		s := &fake{name: "S", answer: map[string]string{"1": c.server}}
		libs := map[string]Library{"L": l, "S": s}
		// The order of the copies doesn't matter.
		for _, copies := range [][]Copy{{{"L", "1"}, {"S", "1"}}, {{"S", "1"}, {"L", "1"}}} {
			ts, i, err := Pick(context.Background(), libs, copies, c.prefer)
			want := []string{"L", "S"}[c.want]
			if err != nil || len(ts) == 0 || copies[i].Library != want {
				t.Errorf("%+v: got %v, copy %d of %v, %v", c, ts, i, copies, err)
			}
		}
		if c.local == "flac" && c.prefer.Valid() == PreferLossless && s.asked > 0 {
			t.Errorf("%+v: asked the server for nothing", c)
		}
	}
}

func TestPickPassesOverLeftovers(t *testing.T) {
	s := &fake{name: "S", answer: map[string]string{"old": "empty", "new": "flac"}}
	libs := map[string]Library{"S": s}
	if _, i, err := Pick(context.Background(), libs, []Copy{{"S", "old"}, {"S", "new"}, {"gone", "x"}}, ""); i != 1 || err != nil {
		t.Errorf("copy %d, %v", i, err)
	}
	if ts, _, err := Pick(context.Background(), libs, []Copy{{"S", "old"}}, ""); len(ts) != 0 || err != nil {
		t.Errorf("only a leftover: %v %v", ts, err)
	}
	if _, _, err := Pick(context.Background(), libs, []Copy{{"gone", "x"}}, ""); err == nil {
		t.Error("no error without a library")
	}
}

func TestPickDoesNotWaitLong(t *testing.T) {
	t.Parallel()
	libs := map[string]Library{
		"L": &fake{name: "L", local: true, answer: map[string]string{"1": "mp3"}},
		"S": &fake{name: "S", answer: map[string]string{"1": "hang", "2": "hang"}}}
	begin := time.Now()
	_, i, err := Pick(context.Background(), libs, []Copy{{"S", "1"}, {"S", "2"}, {"L", "1"}}, "")
	if d := time.Since(begin); i != 2 || err != nil || d > patience+time.Second {
		t.Errorf("copy %d, %v, after %s", i, err, d)
	}
}

func TestTwins(t *testing.T) {
	libs := map[string]Library{"L": &fake{local: true}, "S": &fake{}, "T": &fake{}}
	got := Twins([]Album{
		{Copies: []Copy{{"S", "1"}, {"L", "a"}, {"T", "2"}}},
		{Copies: []Copy{{"L", "b"}}},
		{Copies: []Copy{{"S", "3"}}},
	}, libs)
	if fmt.Sprint(got) != "map[{L a}:[{S 1} {T 2}]]" {
		t.Errorf("got %v", got)
	}
	in := []Track{{Title: "Intro", Number: 1}, {Title: "Intro", Number: 5}, {Title: "Song!", Number: 2}}
	for _, c := range []struct {
		t    Track
		want int
	}{{Track{Title: "intro", Number: 5, Disc: 1}, 1}, {Track{Title: "Song", Number: 3}, 2}, {Track{Title: "Else", Number: 1}, -1}} {
		if i := SameTrack(c.t, in); i != c.want {
			t.Errorf("%+v: %d, want %d", c.t, i, c.want)
		}
	}
}

func TestSortAndArtists(t *testing.T) {
	day := func(n int) time.Time { return time.Unix(int64(n)*86400, 0) }
	as := Merge(
		List{"S", []Album{{ID: "1", Artist: "Björk", Title: "Beta", Year: 1990, Added: day(1)}, {ID: "2", Artist: "Abba", Title: "Zeta", Year: 2000, Added: day(5)}}},
		List{"L", []Album{{ID: "1", Artist: "BJORK", Title: "alpha", Year: 2010, Added: day(3)}, {ID: "2", Artist: "Björk", Title: "Beta", Year: 1990, Added: day(9)}}})
	for by, want := range map[Order]string{ByArtist: "Zeta Beta alpha", "": "Zeta Beta alpha", ByTitle: "alpha Beta Zeta", ByYear: "alpha Zeta Beta", ByAdded: "Beta Zeta alpha"} {
		var got []string
		for _, a := range Sort(as, by) {
			got = append(got, a.Title)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %v, want %s", by, got, want)
		}
	}
	if got := fmt.Sprint(Artists(as)); got != "[{abba Abba 1 [S]} {bjork Björk 2 [S L]}]" {
		t.Errorf("artists %s", got)
	}
}

func TestMerge(t *testing.T) {
	server := List{"S", []Album{
		{ID: "1", Artist: "The Zebras", Title: "Alpha", Tracks: 2},
		{ID: "2", Artist: "Hüsker Dü", Title: "New Day Rising", Tracks: 15, Year: 1985},
		{ID: "3", Artist: "Hüsker Dü", Title: "New Day Rising", Tracks: 15},
		{ID: "4", Artist: "Hüsker Dü", Title: "New Day Rising", Tracks: 23},
		{ID: "5", Artist: "X", Title: "()", Tracks: 1}, {ID: "6", Artist: "X", Title: "?", Tracks: 1},
	}}
	local := List{"L", []Album{{ID: "a", Artist: "HUSKER DU", Title: "New Day Rising!", Tracks: 15}, {ID: "b", Artist: "Yak", Title: "Z", Tracks: 1}}}
	got := ""
	for _, a := range Merge(server, local) {
		got += fmt.Sprint(a.Title, a.Tracks, a.Copies, "; ")
	}
	if want := "New Day Rising23 [{S 4}]; New Day Rising15 [{S 2} {S 3} {L a}]; ()1 [{S 5}]; ?1 [{S 6}]; Z1 [{L b}]; Alpha2 [{S 1}]; "; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if n := len(Merge(server)); n != 6 {
		t.Errorf("one library alone shows %d of 6", n)
	}
}

func TestPickServerFirstDoesNotWaitLong(t *testing.T) {
	t.Parallel()
	libs := map[string]Library{
		"L": &fake{name: "L", local: true, answer: map[string]string{"1": "mp3"}},
		"S": &fake{name: "S", answer: map[string]string{"1": "hang"}}}
	begin := time.Now()
	_, i, err := Pick(context.Background(), libs, []Copy{{"S", "1"}, {"L", "1"}}, PreferServer)
	if d := time.Since(begin); i != 1 || err != nil || d > patience+time.Second {
		t.Errorf("copy %d, %v, after %s", i, err, d)
	}
}

func TestSpread(t *testing.T) {
	names := func(ts []Track) (out string) {
		for _, x := range ts {
			out += x.Artist
		}
		return out
	}
	var in []Track
	for _, a := range "AAABBC" {
		in = append(in, Track{Artist: string(a)})
	}
	got := names(Spread(in, "a"))
	if len(got) != 6 || got[0] == 'A' || strings.Contains(got[:4], "AA") {
		t.Error(got)
	}
	if got := names(Spread(in[:3], "")); got != "AAA" {
		t.Error(got)
	}
}
