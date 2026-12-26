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

	var best []Track
	var bestErr error
	which := 0
	for _, i := range order {
		ts, err := libs[copies[i].Library].Tracks(ctx, copies[i].ID)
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
			ctx, cancel = context.WithTimeout(ctx, patience)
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
