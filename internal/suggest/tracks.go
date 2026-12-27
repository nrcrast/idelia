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
		found[i] = pick(ts, func(title string) bool { return s.Given[SongKey(from[i].Name, title)] })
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

// mastered is what is added to a title for the same recording.
var mastered = regexp.MustCompile(`(?i)[(\[–-][^(\[]*\b(remaster|remastered|mono|stereo)\b`)

// song returns what the versions of a title have in common.
func song(title string) string {
	for _, r := range []*regexp.Regexp{other, mastered} {
		if at := r.FindStringIndex(title); at != nil && music.Fold(title[:at[0]]) != "" {
			title = title[:at[0]]
		}
	}
	return music.Fold(title)
}

// SongKey is the same for all versions of an artist's song.
func SongKey(artist, title string) string { return music.Fold(artist) + "\n" + song(title) }

// pick returns up to two different songs that weren't given yet, in their
// usual versions if the artist has any.
func pick(ts []listenbrainz.Track, given func(title string) bool) []listenbrainz.Track {
	var out []listenbrainz.Track
	seen := map[string]bool{}
	for _, usual := range []bool{true, false} {
		any := false
		for _, t := range ts {
			if other.MatchString(t.Title) == usual {
				continue
			}
			any = true
			if k := song(t.Title); len(out) < 2 && !seen[k] && !given(t.Title) {
				seen[k] = true
				out = append(out, t)
			}
		}
		if any {
			break
		}
	}
	return out
}
