// Package music has what every kind of library has in common: albums, tracks
// and the interface the rest of idelia uses them through.
package music

import (
	"context"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Album is one album of a library.
type Album struct {
	ID     string // unique in its library
	Title  string
	Artist string
	Year   int // 0 when unknown
	Tracks int
	Length time.Duration
	Added  time.Time // to the library; zero when unknown

	// Copies says where the album is. Merge fills it in.
	Copies []Copy
}

// Copy is one library's copy of an album.
type Copy struct{ Library, ID string }

// Track is one track of an album.
type Track struct {
	ID     string // unique in its library
	Title  string
	Artist string
	Album  string
	// AlbumID is the album's ID in its library.
	AlbumID string
	Disc    int // 0 when unknown
	Number  int // 0 when unknown
	Length  time.Duration

	Library  string // the name of its library
	Format   string // such as "FLAC"
	Lossless bool

	// Twins are the copies of a local track's album on servers. Its plays
	// count there.
	Twins []Copy `json:",omitempty"`
}

// Library is a server or a folder with music.
type Library interface {
	// Name is what the user calls the library.
	Name() string
	// Local reports whether the music is on this machine.
	Local() bool
	// Albums reads all albums. It calls show with everything known so far,
	// any number of times; the last call has the final list.
	Albums(ctx context.Context, show func([]Album)) error
	// Tracks returns the tracks of an album in playing order.
	Tracks(ctx context.Context, albumID string) ([]Track, error)
	// Search returns tracks that match a text, the best ones first if the
	// library can tell.
	Search(ctx context.Context, text string) ([]Track, error)
	// Source returns the file or address the player opens for a track. It
	// may hold credentials: never show it.
	Source(t Track) (string, error)
}

// Fold returns s for comparing: without case, accents and punctuation.
func Fold(s string) string {
	var b strings.Builder
	space := false
	for _, r := range norm.NFKD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(unicode.ToLower(r))
		case r == '\'' || r == '’': // don't = dont
		default:
			space = true
		}
	}
	return b.String()
}

// Matches reports whether each of the words, which Fold has made, is in one
// of the texts.
func Matches(words []string, texts ...string) bool {
	in := Fold(strings.Join(texts, " "))
	for _, w := range words {
		if !strings.Contains(in, w) {
			return false
		}
	}
	return true
}

// Printable returns s without control characters, which could otherwise
// reach the terminal from a file's tags.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}
