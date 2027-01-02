// Package suggest finds music the user may like: artists they don't own, and
// new releases. How it works is described in docs/how-suggestions-work.md.
package suggest

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	voters     = 2  // artists that have to agree on a suggestion
	perLead    = 2  // suggestions that owe most to the same artist
	known      = 6  // plays from which an artist isn't new to the user
	liked      = 20 // plays from which their releases are of interest
	maxSimilar = 20 // new releases by similar artists
	reasons    = 3
)

// Data is all that is needed to make the lists. Artists are named by
// music.Fold of their names, the only thing all services have in common.
type Data struct {
	Lately, Past []Seed
	Plays        map[string]int    // of artists, ever
	Liked        map[string]int    // the same for ListenBrainz's IDs, from liked on
	Artists      map[string]Artist // that got a vote
	Owned        map[string]bool   // artists
	Titles       map[string]bool   // albums owned, by titleKey
	Releases     []listenbrainz.Release
}

// Seed is an artist the user plays, whose similar artists get votes.
type Seed struct {
	Name  string
	Plays int
	// Weight is Plays, with older plays counting less in Lately.
	Weight float64
	// Similar has a list from each service, best first.
	Similar [][]string
}

// Artist is an artist that may be suggested.
type Artist struct {
	Name      string
	ID        string   `json:",omitempty"` // ListenBrainz's; empty when unknown
	Listeners int      `json:",omitempty"` // on ListenBrainz; 0 when unknown
	Genres    []string `json:",omitempty"`
	Qobuz     string   `json:",omitempty"`
}

// Settings tune the lists.
type Settings struct {
	Taste   int      // 1 for what was played lately, to 5 for the past
	Fame    int      // 1 for famous artists, to 5 for rare ones
	Count   int      // of suggestions
	Without []string // genres
	// Skip has artists to leave out, by music.Fold of their names.
	Skip map[string]bool
	// Given has the songs of earlier weeks, by SongKey.
	Given map[string]bool
}

// Default has the settings to start with.
var Default = Settings{Taste: 3, Fame: 3, Count: 10}

var (
	pastShare = [...]float64{0, 0.2, 0.4, 0.7, 1}
	// The number of listeners the steps from famous to rare aim at.
	listeners = [...]float64{300_000, 100_000, 30_000, 10_000, 3_000}
)

// How far from that number, as a power of ten, an artist may be before it
// counts clearly less.
const spread = 0.35

// Suggestion is an artist with the user's artists that led to it, the most
// important first.
type Suggestion struct {
	Artist
	Because []Reason
	score   float64
}

// Reason is an artist the user played.
type Reason struct {
	Name   string
	Plays  int
	Lately bool // the plays are from the last months, not all there ever were
}

// New returns artists the user neither owns nor knows.
func (d Data) New(s Settings) []Suggestion {
	all := d.score(s, func(k string) bool { return !d.Owned[k] && d.Plays[k] < known && !s.Skip[k] })
	var out []Suggestion
	lead := map[string]int{}
	for _, x := range all {
		if len(out) == s.Count {
			break
		}
		if by := x.Because[0].Name; lead[by] < perLead {
			lead[by]++
			out = append(out, x)
		}
	}
	return out
}

// score adds up the votes for the artists that may be suggested.
func (d Data) score(s Settings, may func(key string) bool) []Suggestion {
	type votes struct {
		sum float64
		by  map[string]float64
	}
	past := pastShare[s.Taste-1]
	total := map[string]*votes{}
	why := map[string]Reason{}
	agree := map[string]map[string]bool{}
	for _, l := range []struct {
		seeds  []Seed
		weight float64
		lately bool
	}{{d.Lately, 1 - past, true}, {d.Past, past, false}} {
		sums, by := map[string]float64{}, map[string]map[string]float64{}
		top := 0.0
		for _, seed := range l.seeds {
			if _, there := why[seed.Name]; !there {
				why[seed.Name] = Reason{Name: seed.Name, Plays: seed.Plays, Lately: l.lately}
			}
			for _, list := range seed.Similar {
				for place, k := range list {
					v := math.Sqrt(seed.Weight) / (1 + float64(place)/10)
					sums[k] += v
					top = max(top, sums[k])
					if by[k] == nil {
						by[k] = map[string]float64{}
					}
					by[k][seed.Name] += v
					if agree[k] == nil {
						agree[k] = map[string]bool{}
					}
					agree[k][seed.Name] = true
				}
			}
		}
		if l.weight == 0 {
			continue
		}
		for k, v := range sums {
			t := total[k]
			if t == nil {
				t = &votes{by: map[string]float64{}}
				total[k] = t
			}
			t.sum += l.weight * v / top
			for n, v := range by[k] {
				t.by[n] += l.weight * v / top
			}
		}
	}
	var out []Suggestion
	for k, t := range total {
		a := d.Artists[k]
		if len(agree[k]) < voters || !may(k) || a.has(s.Without) {
			continue
		}
		x := Suggestion{Artist: a, score: t.sum}
		names := make([]string, 0, len(t.by))
		for n := range t.by {
			names = append(names, n)
		}
		slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(t.by[b], t.by[a]), strings.Compare(a, b)) })
		for _, n := range names[:min(reasons, len(names))] {
			x.Because = append(x.Because, why[n])
		}
		out = append(out, x)
	}
	typical := middle(out)
	for i := range out {
		n := out[i].Listeners
		if n == 0 {
			n = typical // as if it were like the others
		}
		off := (math.Log10(float64(max(n, 1))) - math.Log10(listeners[s.Fame-1])) / spread
		out[i].score *= math.Exp(-off * off / 2)
	}
	slices.SortFunc(out, func(a, b Suggestion) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.Name, b.Name))
	})
	return out
}

// middle returns the listeners of the artist in the middle.
func middle(xs []Suggestion) int {
	var ns []int
	for _, x := range xs {
		if x.Listeners > 0 {
			ns = append(ns, x.Listeners)
		}
	}
	if len(ns) == 0 {
		return 1
	}
	slices.Sort(ns)
	return ns[len(ns)/2]
}

// has reports whether the artist is of one of the genres: "metal" is also
// "death metal".
func (a Artist) has(genres []string) bool {
	for _, g := range genres {
		g = music.Fold(g)
		if g == "" {
			continue
		}
		for _, of := range a.Genres {
			if strings.Contains(" "+music.Fold(of)+" ", " "+g+" ") {
				return true
			}
		}
	}
	return false
}

// Kinds says which new releases to list.
type Kinds struct {
	From, To time.Time // days, both included
	Singles  bool
	Similar  bool // also by artists similar to those the user likes
}

// Release is a new release with the reason for it.
type Release struct {
	listenbrainz.Release
	Plays   int      // of the artist, if the user likes them
	Because []Reason // otherwise
	Qobuz   string   // the artist's page
}

// Fresh has the new releases for the user.
type Fresh struct {
	Liked, Similar []Release
	Reissues       []Release // of either, probably with old music
}

// Fresh returns new releases that aren't in the library: by artists the user
// likes, the most played first, and by similar ones, the best first.
func (d Data) Fresh(s Settings, k Kinds) Fresh {
	ids := map[string]Suggestion{}
	place := map[string]int{}
	if k.Similar {
		for i, x := range d.score(s, func(k string) bool { return !s.Skip[k] }) {
			if x.ID != "" {
				ids[x.ID], place[x.ID] = x, i
			}
		}
	}
	first, last := k.From.Format(time.DateOnly), k.To.Format(time.DateOnly)
	var f Fresh
	order := map[string]int{}
	for _, r := range d.Releases {
		kind := r.Kind == "Album" || r.Kind == "EP" || k.Singles && r.Kind == "Single"
		if !kind || r.Secondary != "" || r.Date < first || r.Date > last || d.Titles[titleKey(r.Artist, r.Title)] {
			continue
		}
		x := Release{Release: r}
		at := math.MaxInt
		for _, id := range r.ArtistIDs {
			x.Plays = max(x.Plays, d.Liked[id])
			if s, ok := ids[id]; ok && place[id] < at {
				at, x.Because, x.Qobuz = place[id], s.Because, s.Qobuz
			}
		}
		order[r.ID] = at
		switch {
		case x.Plays == 0 && x.Because == nil:
		case oldMusic.MatchString(r.Title):
			f.Reissues = append(f.Reissues, x)
		case x.Plays > 0:
			f.Liked = append(f.Liked, x)
		default:
			f.Similar = append(f.Similar, x)
		}
	}
	sort := func(xs []Release) {
		slices.SortFunc(xs, func(a, b Release) int {
			return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(order[a.ID], order[b.ID]),
				strings.Compare(b.Date, a.Date), strings.Compare(a.ID, b.ID))
		})
	}
	sort(f.Liked)
	sort(f.Similar)
	sort(f.Reissues)
	f.Similar = f.Similar[:min(maxSimilar, len(f.Similar))]
	return f
}

var (
	oldMusic = regexp.MustCompile(`(?i)\b(anniversary|deluxe|expanded|remaster(ed)?|reissue|bonus|box ?set|demos|outtakes|rarities|unreleased|best of|greatest hits|anthology|the complete|(19|20)\d\d\s?[-–]\s?((19|20)?\d\d))\b`)
	seasonal = regexp.MustCompile(`(?i)(\b(christmas|xmas|x-mas|santa|yule(tide)?|hanukkah|chanukah|navidad|jingle bells?|sleigh ride|winter wonderland|let it snow|silent night|little drummer boy)\b|\bno[eë]l\b|weihnacht)`)
)

func titleKey(artist, title string) string { return music.Fold(artist) + "\n" + music.Fold(title) }
