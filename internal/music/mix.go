package music

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Prefer says which copy of an album to use when several libraries have it.
type Prefer string

const (
	PreferLossless Prefer = "lossless" // lossless before lossy, then local; the default
	PreferLocal    Prefer = "local"
	PreferServer   Prefer = "server"
)

// Valid returns p, or the default if p isn't one of the choices.
func (p Prefer) Valid() Prefer {
	if p == PreferLocal || p == PreferServer {
		return p
	}
	return PreferLossless
}

// patience is how long another library may take to answer when a playable
// copy is already at hand.
const patience = 3 * time.Second

// List is what one library has.
type List struct {
	Library string
	Albums  []Album
}

// Merge makes one sorted list. The same album in several places, or several
// times in one, becomes one album with several copies: same artist, title and
// number of tracks, in any spelling. A single list isn't merged, so that
// everything in it can be seen.
func Merge(lists ...List) []Album {
	type sortable struct {
		artist, title string
		Album
	}
	var out []sortable
	at := map[string]int{} // by key
	for _, l := range lists {
		for _, a := range l.Albums {
			c := Copy{l.Library, a.ID}
			s := sortable{key(a.Artist), key(a.Title), a}
			k := s.artist + "\x00" + s.title + "\x00" + strconv.Itoa(a.Tracks)
			if len(lists) == 1 {
				k = a.ID
			} else if i, ok := at[k]; ok {
				out[i].Copies = append(out[i].Copies, c)
				for _, g := range a.Genres {
					if !slices.Contains(out[i].Genres, g) {
						out[i].Genres = append(slices.Clip(out[i].Genres), g)
					}
				}
				out[i].Added = later(out[i].Added, a.Added)
				out[i].Changed = later(out[i].Changed, a.Changed)
				out[i].Plays, out[i].Played = max(out[i].Plays, a.Plays), later(out[i].Played, a.Played)
				continue
			}
			at[k] = len(out)
			s.ID, s.Copies = k, []Copy{c}
			s.artist = strings.TrimPrefix(s.artist, "the ")
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b sortable) int {
		return cmp.Or(cmp.Compare(a.artist, b.artist), cmp.Compare(a.Year, b.Year), cmp.Compare(a.title, b.title))
	})
	as := make([]Album, len(out))
	for i, s := range out {
		as[i] = s.Album
	}
	return as
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Order is how albums are listed.
type Order string

const (
	ByArtist Order = "artist" // the default
	ByTitle  Order = "title"
	ByYear   Order = "year"  // newest first
	ByAdded  Order = "added" // newest first
	// ByChanged has what was added or changed last first, such as an album
	// that was replaced with a better copy.
	ByChanged Order = "changed"
)

// Sort returns albums, which Merge has made, in another order.
func Sort(as []Album, by Order) []Album {
	as = slices.Clone(as)
	switch by {
	case ByTitle:
		titles := map[string]string{}
		for _, a := range as {
			titles[a.ID] = key(a.Title)
		}
		slices.SortStableFunc(as, func(a, b Album) int { return cmp.Compare(titles[a.ID], titles[b.ID]) })
	case ByYear:
		slices.SortStableFunc(as, func(a, b Album) int { return cmp.Compare(b.Year, a.Year) })
	case ByAdded:
		slices.SortStableFunc(as, func(a, b Album) int { return b.Added.Compare(a.Added) })
	case ByChanged:
		slices.SortStableFunc(as, func(a, b Album) int { return later(b.Added, b.Changed).Compare(later(a.Added, a.Changed)) })
	}
	return as
}

// Artist is an artist with albums.
type Artist struct {
	ID        string // the same for every spelling
	Name      string
	Albums    int
	Libraries []string
}

// Artists returns the artists of albums that Merge has made.
func Artists(as []Album) []Artist {
	var out []Artist
	at := map[string]int{}
	for _, a := range as {
		id := ArtistID(a.Artist)
		i, ok := at[id]
		if !ok {
			i = len(out)
			at[id] = i
			out = append(out, Artist{ID: id, Name: a.Artist})
		}
		out[i].Albums++
		for _, c := range a.Copies {
			if !slices.Contains(out[i].Libraries, c.Library) {
				out[i].Libraries = append(out[i].Libraries, c.Library)
			}
		}
	}
	return out
}

// ArtistID stands for an artist's name in every spelling.
func ArtistID(name string) string {
	if k := key(name); k != "" {
		return k
	}
	return "\x00" // without a name
}

// Twins finds, for every local album that a server has too, the servers'
// copies. as is a list that Merge has made of all libraries.
func Twins(as []Album, libs map[string]Library) map[Copy][]Copy {
	out := map[Copy][]Copy{}
	for _, a := range as {
		var here, there []Copy
		for _, c := range a.Copies {
			if l := libs[c.Library]; l != nil && l.Local() {
				here = append(here, c)
			} else if l != nil {
				there = append(there, c)
			}
		}
		if len(there) == 0 {
			continue
		}
		for _, c := range here {
			out[c] = there
		}
	}
	return out
}

// SameTrack finds the track in another copy of its album, by its title and
// place. It returns -1 if there is none.
func SameTrack(t Track, in []Track) int {
	byTitle := -1
	for i, x := range in {
		if key(x.Title) != key(t.Title) {
			continue
		}
		if x.Number == t.Number && max(x.Disc, 1) == max(t.Disc, 1) {
			return i
		}
		if byTitle < 0 {
			byTitle = i
		}
	}
	return byTitle
}

// key is Fold, except for names without letters or digits.
func key(s string) string {
	if f := Fold(s); f != "" {
		return f
	}
	return strings.ToLower(strings.TrimSpace(s))
}

// Pick returns the tracks of the copy to use, and which copy that is. Copies
// that can't be read or have no tracks are passed over.
func Pick(ctx context.Context, libs map[string]Library, copies []Copy, prefer Prefer) ([]Track, int, error) {
	prefer = prefer.Valid()
	order := make([]int, 0, len(copies))
	for i, c := range copies {
		if libs[c.Library] != nil {
			order = append(order, i)
		}
	}
	first := func(i int) int {
		if libs[copies[i].Library].Local() != (prefer == PreferServer) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(order, func(a, b int) int { return first(a) - first(b) })

	remote := ctx // for asking libraries elsewhere
	if len(order) > 0 && libs[copies[order[len(order)-1]].Library].Local() {
		// The last resort is on this machine, so don't wait long for others.
		var cancel context.CancelFunc
		remote, cancel = context.WithTimeout(ctx, patience)
		defer cancel()
	}

	var best []Track
	var bestErr error
	which := 0
	for _, i := range order {
		lib, asking := libs[copies[i].Library], ctx
		if !lib.Local() {
			asking = remote
		}
		ts, err := lib.Tracks(asking, copies[i].ID)
		if err != nil {
			if bestErr == nil {
				bestErr = err
			}
			continue
		}
		if len(ts) == 0 {
			continue
		}
		lossless := !slices.ContainsFunc(ts, func(t Track) bool { return !t.Lossless })
		if prefer != PreferLossless || lossless {
			return ts, i, nil
		}
		if best == nil {
			best, which = ts, i
			var cancel context.CancelFunc
			remote, cancel = context.WithTimeout(ctx, patience)
			defer cancel()
		}
	}
	if best != nil {
		return best, which, nil
	}
	if len(order) == 0 {
		bestErr = errors.New("its library is gone")
	}
	return nil, 0, bestErr
}

// Spread changes the order so that no artist follows themself, also not the
// one before the first track, as far as possible.
func Spread(ts []Track, before string) []Track {
	rest, out := slices.Clone(ts), make([]Track, 0, len(ts))
	last := ArtistID(before)
	for len(rest) > 0 {
		i := max(slices.IndexFunc(rest, func(t Track) bool { return ArtistID(t.Artist) != last }), 0)
		out = append(out, rest[i])
		last = ArtistID(rest[i].Artist)
		rest = slices.Delete(rest, i, i+1)
	}
	return out
}
