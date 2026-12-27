package suggest

import (
	"context"
	"regexp"

	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
)

// Track is a track by an artist who is new to the user.
type Track struct {
	listenbrainz.Track
	Artist  string
	Because []Reason
	Qobuz   string `json:",omitempty"` // the artist's page
}

// Finder returns the most played tracks of an artist, by ListenBrainz's ID.
type Finder func(ctx context.Context, artistID string) ([]listenbrainz.Track, error)

// other are versions that are no good first impression.
var other = regexp.MustCompile(`(?i)[(\[–-][^(\[]*\b(live|remix|mix|demo|acoustic|instrumental|karaoke|edit|version|session)\b`)

// Tracks returns s.Count tracks: one by each artist, then a second one by the
// best of them.
func (d Data) Tracks(ctx context.Context, s Settings, find Finder) ([]Track, error) {
	artists := (s.Count*2 + 2) / 3
	more := s
	more.Count = artists + artists/2 + 2 // some may have no tracks
	var from []Suggestion
	for _, x := range d.New(more) {
		if x.ID != "" {
			from = append(from, x)
		}
	}
	found := make([][]listenbrainz.Track, len(from))
	err := listenbrainz.Each(len(from), func(i int) error {
		ts, err := find(ctx, from[i].ID)
		found[i] = pick(ts)
		return err
	})
	if err != nil {
		return nil, err
	}
	var first, second []Track
	for i, x := range from {
		if len(first) == artists {
			break
		}
		for n, t := range found[i] {
			t := Track{Track: t, Artist: x.Name, Because: x.Because, Qobuz: x.Qobuz}
			if n == 0 {
				first = append(first, t)
			} else {
				second = append(second, t)
			}
		}
	}
	out := append(first, second...)
	return out[:min(s.Count, len(out))], nil
}

// pick returns up to two different songs, in their usual versions if there
// are any.
func pick(ts []listenbrainz.Track) []listenbrainz.Track {
	var out []listenbrainz.Track
	seen := map[string]bool{}
	for _, usual := range []bool{true, false} {
		for _, t := range ts {
			k := music.Fold(t.Title)
			if len(out) < 2 && !seen[k] && other.MatchString(t.Title) != usual {
				seen[k] = true
				out = append(out, t)
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}
