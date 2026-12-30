package suggest

import (
	"cmp"
	"errors"
	"slices"
	"strings"

	"github.com/nrcrast/idelia/internal/music"
)

// The states of something that a program fetches, from the least to the
// furthest.
const (
	NotFound    = "not-found"
	Waiting     = "waiting"
	Searching   = "searching"
	Downloading = "downloading"
	IsFetched   = "fetched"
)

var states = []string{NotFound, Waiting, Searching, Downloading, IsFetched}

const (
	mostFetched = 2000
	mostWords   = 300 // characters in a name or reason
)

// Fetched is how far a program is with something from a Message: a track, or
// a wish if Title is empty. docs/fetchers.md describes it.
type Fetched struct {
	Artist string `json:"artist"`
	Title  string `json:"title,omitempty"`
	Album  string `json:"album,omitempty"`
	State  string `json:"state"`
	Why    string `json:"why,omitempty"`
}

// CheckFetched refuses a report that makes no sense, and shortens long words.
func CheckFetched(fs []Fetched) error {
	if len(fs) > mostFetched {
		return errors.New("there are too many items")
	}
	for i := range fs {
		f := &fs[i]
		if strings.TrimSpace(f.Artist) == "" {
			return errors.New("an item has no artist")
		}
		if !slices.Contains(states, f.State) {
			return errors.New("the states are " + strings.Join(states, ", "))
		}
		for _, s := range []*string{&f.Artist, &f.Title, &f.Album, &f.Why} {
			if r := []rune(*s); len(r) > mostWords {
				*s = string(r[:mostWords])
			}
		}
	}
	return nil
}

// Furthest puts reports together, as far as they are about these tracks and
// wishes. Of several about the same thing, the one that is furthest counts.
func Furthest(reports map[string][]Fetched, week []Track, wishes []Wish) []Fetched {
	about := map[string]bool{}
	for _, t := range week {
		about[Fetched{Artist: t.Artist, Title: t.Title}.key()] = true
	}
	for _, w := range wishes {
		about[Fetched{Artist: w.Artist, Album: w.Album}.key()] = true
	}
	best := Progress{}
	for _, fs := range reports {
		for _, f := range fs {
			k := f.key()
			if !about[k] {
				continue
			}
			was, there := best[k]
			if !there || cmp.Or(slices.Index(states, f.State)-slices.Index(states, was.State), cmp.Compare(was.Why, f.Why)) > 0 {
				best[k] = f
			}
		}
	}
	out := make([]Fetched, 0, len(best))
	for _, f := range best {
		out = append(out, f)
	}
	slices.SortFunc(out, func(x, y Fetched) int { return cmp.Compare(x.key(), y.key()) })
	return out
}

func (f Fetched) key() string {
	if f.Title != "" {
		return "track\x00" + titleKey(f.Artist, f.Title)
	}
	return "wish\x00" + titleKey(f.Artist, f.Album)
}

// Progress finds what is known of a track or wish.
type Progress map[string]Fetched

// NewProgress returns that of some reports.
func NewProgress(fs []Fetched) Progress {
	p := Progress{}
	for _, f := range fs {
		p[f.key()] = f
	}
	return p
}

// Track returns how far a track is.
func (p Progress) Track(artist, title string) (Fetched, bool) {
	f, ok := p[Fetched{Artist: artist, Title: title}.key()]
	return f, ok && title != ""
}

// Wish returns how far an album is, or anything by an artist.
func (p Progress) Wish(artist, album string) (Fetched, bool) {
	f, ok := p[Fetched{Artist: artist, Album: album}.key()]
	return f, ok
}

// Says returns the state in words.
func (f Fetched) Says() string { return strings.ReplaceAll(music.Printable(f.State), "-", " ") }
