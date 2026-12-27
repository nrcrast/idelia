package music

import (
	"cmp"
	"hash/fnv"
	"math"
	"slices"
	"time"
)

const (
	// forgottenAfter is how long ago an album was last played to be suggested
	// again, and newFor how long one that was never played is just new.
	forgottenAfter = 90 * 24 * time.Hour
	newFor         = 30 * 24 * time.Hour
	// fewest is how many tracks an album has at least; singles are left out.
	fewest = 4
)

// Rediscover returns up to n albums worth another look: in turn one that was
// played a lot, but not lately, and one that never was. The choice changes
// every day, and has every artist once. counted says whether plays of an album
// are counted at all.
func Rediscover(as []Album, n int, now time.Time, counted func(Album) bool) []Album {
	type choice struct {
		Album
		rank float64
	}
	var played, never []choice
	day := now.Format(time.DateOnly)
	for _, a := range as {
		if a.Tracks < fewest || !counted(a) {
			continue
		}
		h := fnv.New64a()
		_, _ = h.Write([]byte(day + "\x00" + a.ID))
		u := (float64(h.Sum64()>>11) + 1) / (1<<53 + 1) // random, between 0 and 1
		times := float64(a.Plays) / float64(a.Tracks)
		switch {
		case a.Plays == 0 && now.Sub(a.Added) > newFor:
			never = append(never, choice{a, u})
		case times >= 0.5 && !a.Played.IsZero() && now.Sub(a.Played) > forgottenAfter:
			// Twice as often played is twice as likely.
			played = append(played, choice{a, -math.Log(u) / times})
		}
	}
	var out []Album
	artists := map[string]bool{}
	take := func(from *[]choice) {
		for len(*from) > 0 && len(out) < n {
			a := (*from)[0].Album
			*from = (*from)[1:]
			if id := ArtistID(a.Artist); !artists[id] {
				artists[id] = true
				out = append(out, a)
				return
			}
		}
	}
	for _, l := range [][]choice{played, never} {
		slices.SortStableFunc(l, func(a, b choice) int { return cmp.Compare(a.rank, b.rank) })
	}
	for len(out) < n && len(played)+len(never) > 0 {
		take(&played)
		take(&never)
	}
	return out
}
