package suggest

import (
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// Message is what idelia hands over to another program. It always has
// everything. Its form is described in docs/suggestions.md.
type Message struct {
	Version int      `json:"version"` // 1
	Week    string   `json:"week"`    // its Monday, 2026-12-21
	Tracks  []Song   `json:"tracks"`
	Wishes  []Album  `json:"wishes"`
	Hidden  []string `json:"hidden"` // artists, by music.Fold
	Owned   []Song   `json:"owned"`  // kept apart, but their album is owned by now
}

// Monday returns the first day of the week of t.
func Monday(t time.Time) time.Time {
	y, m, d := t.Date()
	back := (int(t.Weekday()) + 6) % 7
	return time.Date(y, m, d-back, 0, 0, 0, 0, time.UTC)
}

// Song is a track in a Message.
type Song struct {
	Artist    string `json:"artist"`
	Title     string `json:"title"`
	Album     string `json:"album,omitempty"`
	Year      int    `json:"year,omitempty"`
	Seconds   int    `json:"seconds,omitempty"`
	Recording string `json:"recording,omitempty"` // MusicBrainz ID
}

// Album is a wish in a Message.
type Album struct {
	Artist string `json:"artist"`
	Album  string `json:"album,omitempty"` // empty for anything by the artist
	Date   string `json:"date,omitempty"`  // of a new release; may be in the future
}

// NewMessage returns a message without what is hidden or owned. there has the
// IDs of tracks that are owned although their album isn't.
func NewMessage(monday time.Time, week []Track, r Reactions, own Owned, there map[string]bool) Message {
	m := Message{Version: 1, Week: monday.Format(time.DateOnly), Tracks: []Song{}, Wishes: []Album{}, Hidden: []string{}, Owned: []Song{}}
	for _, t := range week {
		if r.Hides(t.Artist) || there[t.ID] || own.Album(t.Artist, t.Album) {
			continue
		}
		m.Tracks = append(m.Tracks, Song{Artist: t.Artist, Title: t.Title, Album: t.Album, Year: t.Year, Seconds: t.Seconds, Recording: t.ID})
	}
	seen := map[string]bool{}
	for _, w := range r.Wishes {
		if k := titleKey(w.Artist, w.Album); !own.Has(w) && !seen[k] { // wishes for two tracks of an album are one
			seen[k] = true
			m.Wishes = append(m.Wishes, Album{Artist: w.Artist, Album: w.Album, Date: w.Date})
		}
	}
	m.Hidden = append(m.Hidden, r.No...)
	return m
}

// Is reports whether a track in a library is this one.
func (t Track) Is(x music.Track) bool {
	artist, by := music.Fold(t.Artist), music.Fold(x.Artist)
	return music.Fold(t.Title) == music.Fold(x.Title) && (by == artist || strings.HasPrefix(by, artist+" feat"))
}
