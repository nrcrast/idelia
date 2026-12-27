package suggest

import (
	"slices"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// Lists are what is new to the user, all together.
type Lists struct {
	Monday  time.Time // of the week that Week is for
	Week    []Track
	Fresh   Fresh
	Artists []Suggestion
	Note    string // what is missing, if anything
}

// Wish is something to get: an album, a track, or anything by an artist.
type Wish struct {
	Artist string
	Title  string `json:",omitempty"` // of the track
	Album  string `json:",omitempty"`
	Date   string `json:",omitempty"` // 2026-12-27, of a new release
	Qobuz  string `json:",omitempty"` // the artist's page
}

// Reactions are what the user said about suggestions.
type Reactions struct {
	No       []string // artists that aren't of interest, by music.Fold
	Known    []string // and those already known from elsewhere
	Releases []string // IDs of new releases that aren't of interest
	Wishes   []Wish
}

// Hides reports whether an artist shouldn't be suggested.
func (r Reactions) Hides(artist string) bool {
	k := music.Fold(artist)
	return slices.Contains(r.No, k) || slices.Contains(r.Known, k)
}

// Skip returns those artists for Settings, with more.
func (r Reactions) Skip(more map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range more {
		out[k] = true
	}
	for _, k := range slices.Concat(r.No, r.Known) {
		out[k] = true
	}
	return out
}

// Owned tells what is in the library.
type Owned struct{ artists, titles map[string]bool }

// NewOwned notes the artists and titles of albums.
func NewOwned(as []music.Album) Owned {
	o := Owned{map[string]bool{}, map[string]bool{}}
	for _, al := range as {
		o.artists[music.Fold(al.Artist)] = true
		o.titles[titleKey(al.Artist, al.Title)] = true
	}
	return o
}

// Artist reports whether there is an album by the artist.
func (o Owned) Artist(name string) bool { return o.artists[music.Fold(name)] }

// Album reports whether there is an album of that name by the artist.
func (o Owned) Album(artist, title string) bool { return o.titles[titleKey(artist, title)] }

// Has reports whether a wish has come true.
func (o Owned) Has(w Wish) bool {
	if w.Album != "" {
		return o.Album(w.Artist, w.Album)
	}
	return o.Artist(w.Artist)
}
