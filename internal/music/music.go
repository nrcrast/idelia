// Package music has what every kind of library has in common: albums, tracks
// and the interface the rest of idelia uses them through.
package music

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Album is one album of a library.
type Album struct {
	ID     string // unique in its library
	Title  string
	Artist string
	Year   int      // 0 when unknown
	Genres []string // as in the tags
	Tracks int
	Length time.Duration
	Added  time.Time // to the library; zero when unknown
	// Changed is when it was added or one of its files last changed, or about
	// then; zero when unknown.
	Changed time.Time
	Plays   int       // of its tracks, together, as far as a server counts them
	Played  time.Time // last; zero when never or unknown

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
	// DiscTitle is the disc's own title, if it is known. Only Tracks has it.
	DiscTitle string `json:",omitempty"`
	Length    time.Duration

	Library  string // the name of its library
	Format   string // such as "FLAC"
	Lossless bool
	// Cover is what a server calls its cover, if it says so.
	Cover string `json:",omitempty"`

	// TrackGain and AlbumGain even out the loudness, if a server knows them.
	TrackGain *Gain `json:",omitempty"`
	AlbumGain *Gain `json:",omitempty"`

	// Twins are the copies of a local track's album on servers. Its plays
	// count there.
	Twins []Copy `json:",omitempty"`
}

// Gain is a ReplayGain value.
type Gain struct {
	DB   float64 // to add
	Peak float64 // the loudest sample, of 1; 0 when unknown
}

// Key is the same for the same track of an album in every library.
func (t Track) Key() string {
	return key(t.Artist) + "\x00" + key(t.Album) + "\x00" + key(t.Title) + "\x00" + strconv.Itoa(max(t.Disc, 1)) + "\x00" + strconv.Itoa(t.Number)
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
	// Check returns why the library can't be used now, or nil. The error is
	// ErrUnreachable or ErrRefused.
	Check(ctx context.Context) error
}

// Why a library can't be used. Errors that wrap them say more.
var (
	ErrUnreachable = errors.New("can't be reached")
	ErrRefused     = errors.New("the login was refused")
)

type failure struct {
	kind error
	text string
}

func (f failure) Error() string { return f.text }
func (f failure) Unwrap() error { return f.kind }

// Unreachable returns an ErrUnreachable that reads as text.
func Unreachable(text string) error { return failure{ErrUnreachable, text} }

// Refused returns an ErrRefused that reads as text.
func Refused(text string) error { return failure{ErrRefused, text} }

// Fold returns s for comparing: without case, accents and punctuation. Single
// letters in a row become one word, so that "R.E.M." is "rem".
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
	return initials(b.String())
}

func initials(s string) string {
	var b strings.Builder
	was := false // the word before is a single letter
	for i, w := range strings.Fields(s) {
		r, n := utf8.DecodeRuneInString(w)
		is := n == len(w) && unicode.IsLetter(r)
		if i > 0 && !(is && was) {
			b.WriteByte(' ')
		}
		b.WriteString(w)
		was = is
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

// Closeness says how well a name fits the words, which Fold has made: 0 if it
// is the same, 1 if each of them begins a word of it, and 2 otherwise.
func Closeness(words []string, name string) int {
	in := Fold(name)
	if in == strings.Join(words, " ") {
		return 0
	}
	for _, w := range words {
		if !strings.Contains(" "+in, " "+w) {
			return 2
		}
	}
	return 1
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
