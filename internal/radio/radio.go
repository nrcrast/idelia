// Package radio chooses artists for music like that of one artist. It asks
// nobody: it works with lists of similar artists.
package radio

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/nrcrast/idelia/internal/music"
)

const (
	// Enough similar artists make a varied station; with fewer, those similar
	// to them are worth asking for.
	Enough = 8

	most       = 40     // artists of a station, so that it stays close
	close      = 2.0    // a server's short list counts more than ListenBrainz's
	further    = 0.5    // for artists similar to the similar ones
	seedShare  = 1. / 8 // of the tracks are by the first artist, so that it doesn't drift
	artistRest = 5      // tracks until an artist may return
)

// Artist is an artist of a station. Weight says how often it plays.
type Artist struct {
	Key    string // as music.ArtistID gives it
	Weight float64
}

// Lists are the names of similar artists, best first.
type Lists struct {
	Server       []string
	ListenBrainz []string
	// Further has a list for each of the best similar artists, if there
	// were too few.
	Further [][]string
}

// Artists returns the artists for music like that of seed, the best first, and
// the seed itself at the start. Only those that has reports are used.
func Artists(seed string, l Lists, has func(key string) bool) []Artist {
	key := music.ArtistID(seed)
	weights := map[string]float64{}
	add := func(names []string, by float64) {
		seen := map[string]bool{key: true}
		for i, n := range names {
			k := music.ArtistID(n)
			if seen[k] || !has(k) {
				continue
			}
			seen[k] = true
			weights[k] += by / math.Sqrt(float64(i+1))
		}
	}
	add(l.Server, close)
	add(l.ListenBrainz, 1)
	for _, names := range l.Further {
		add(names, close*further/float64(len(l.Further)))
	}
	out := make([]Artist, 0, len(weights))
	for k, w := range weights {
		out = append(out, Artist{k, w})
	}
	slices.SortFunc(out, func(a, b Artist) int { return cmp.Or(cmp.Compare(b.Weight, a.Weight), cmp.Compare(a.Key, b.Key)) })
	out = out[:min(most, len(out))]
	total := 0.0
	for _, a := range out {
		total += a.Weight
	}
	if !has(key) {
		return out
	}
	return slices.Insert(out, 0, Artist{key, max(total, 1) * seedShare / (1 - seedShare)})
}

// Next chooses the artist of the next track, after tracks by the artists in
// before. None returns within 5 tracks unless there are too few.
func Next(as []Artist, before []string) string {
	for rest := min(artistRest, len(before)); ; rest-- {
		recent := before[len(before)-rest:]
		total := 0.0
		for _, a := range as {
			if !slices.Contains(recent, a.Key) {
				total += a.Weight
			}
		}
		if total == 0 {
			if rest == 0 {
				return ""
			}
			continue
		}
		at := rand.Float64() * total
		last := ""
		for _, a := range as {
			if slices.Contains(recent, a.Key) {
				continue
			}
			last = a.Key
			if at -= a.Weight; at < 0 {
				break
			}
		}
		return last
	}
}
