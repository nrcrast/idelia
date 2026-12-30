// Package share combines what the user's devices share: wishes, reactions,
// stations and settings. It knows neither the network nor the disk.
package share

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

// Version is that of the messages.
const Version = 1

const (
	remembered = 365 * 24 * time.Hour // for things taken off
	ahead      = 5 * time.Minute      // that a computer's clock may be
)

// What a change does. The second of each pair takes the first back.
const (
	Wish, Unwish         = "wish", "unwish"
	Hide, Unhide         = "hide", "unhide"
	Know, Unknow         = "know", "unknow"
	Skip, Unskip         = "skip-release", "unskip-release"
	Station, DropStation = "station", "remove-station"
	Setting              = "setting"
)

// Change is one thing the user did on a computer.
type Change struct {
	ID          string              `json:"id"`
	At          time.Time           `json:"at"`
	Do          string              `json:"do"`
	Wish        *suggest.Wish       `json:"wish,omitempty"`
	Name        string              `json:"name,omitempty"` // an artist, by music.Fold, or a release's ID
	Station     *music.Station      `json:"station,omitempty"`
	Suggestions *config.Suggestions `json:"settings,omitempty"`
}

// what returns the thing that a change is about, and whether it is there
// afterwards. ok is false for a change that makes no sense here.
func (c Change) what() (thing string, on, ok bool) {
	key := func(kind string, parts ...string) string {
		b, _ := json.Marshal(append([]string{kind}, parts...))
		return string(b)
	}
	switch c.Do {
	case Wish, Unwish:
		if c.Wish == nil || c.Wish.Artist == "" {
			return "", false, false
		}
		return key(Wish, music.Fold(c.Wish.Artist), music.Fold(c.Wish.Album), music.Fold(c.Wish.Title)), c.Do == Wish, true
	case Hide, Unhide:
		return key(Hide, c.Name), c.Do == Hide, c.Name != ""
	case Know, Unknow:
		return key(Know, c.Name), c.Do == Know, c.Name != ""
	case Skip, Unskip:
		return key(Skip, c.Name), c.Do == Skip, c.Name != ""
	case Station, DropStation:
		if c.Station == nil || !c.Station.Is() {
			return "", false, false
		}
		s := *c.Station
		return key(Station, music.Fold(s.Like), s.Genre, strconv.Itoa(s.From), strconv.Itoa(s.To)), c.Do == Station, true
	case Setting:
		return Setting, true, c.Suggestions != nil
	}
	return "", false, false
}

// before reports whether d wins over c.
func (c Change) before(d Change) bool {
	if n := c.At.Compare(d.At); n != 0 {
		return n < 0
	}
	return c.ID < d.ID
}

// joined reports whether a change is what a computer had when it joined. It
// adds what isn't known yet, and wins over nothing.
func (c Change) joined() bool { return c.At.Year() < 2000 }

// State is what is shared: the last change to each thing.
type State map[string]Change

// Apply adds a change. known is false if this version can't read it; changed
// tells whether it made a difference.
func (s State) Apply(c Change, now time.Time) (known, changed bool) {
	thing, on, ok := c.what()
	if !ok {
		return false, false
	}
	if c.At.After(now.Add(ahead)) {
		c.At = now
	}
	was, there := s[thing]
	if there && (c.joined() || !was.before(c)) {
		return true, false
	}
	s[thing] = c
	_, wasOn, _ := was.what()
	return true, c.Do == Setting || on != (there && wasOn)
}

// Grant takes off the wishes that have come true.
func (s State) Grant(has func(suggest.Wish) bool, now time.Time) {
	for thing, c := range s {
		if c.Do != Wish || !has(*c.Wish) {
			continue
		}
		if !c.At.Before(now) { // that computer's clock is ahead
			now = c.At.Add(time.Millisecond)
		}
		c.ID, c.At, c.Do = newID(), now, Unwish
		s[thing] = c
	}
}

// Prune forgets things that were taken off long ago.
func (s State) Prune(now time.Time) {
	maps.DeleteFunc(s, func(_ string, c Change) bool {
		_, on, _ := c.what()
		return !on && now.Sub(c.At) > remembered
	})
}

// Shared is a State as the screens need it.
type Shared struct {
	Reactions suggest.Reactions
	Stations  []music.Station
	// Suggestions is nil until a computer has sent its settings.
	Suggestions *config.Suggestions
}

// Shared returns what is there, the latest first.
func (s State) Shared() Shared {
	var out Shared
	cs := slices.Collect(maps.Values(s))
	slices.SortFunc(cs, func(x, y Change) int { return cmp.Or(y.At.Compare(x.At), cmp.Compare(y.ID, x.ID)) })
	for _, c := range cs {
		if _, on, _ := c.what(); on {
			out.add(c)
		}
	}
	return out
}

func (x *Shared) add(c Change) {
	r := &x.Reactions
	switch c.Do {
	case Wish:
		r.Wishes = append(r.Wishes, *c.Wish)
	case Hide:
		r.No = append(r.No, c.Name)
	case Know:
		r.Known = append(r.Known, c.Name)
	case Skip:
		r.Releases = append(r.Releases, c.Name)
	case Station:
		x.Stations = append(x.Stations, *c.Station)
	case Setting:
		x.Suggestions = c.Suggestions
	}
}

// With returns what is shared after changes that the server doesn't have yet,
// from the oldest to the latest.
func (x Shared) With(cs []Change) Shared {
	s := State{}
	for _, c := range x.Changes(Shared{}, time.Time{}) {
		s.Apply(c, c.At)
	}
	for i, c := range cs {
		c.At, c.ID = time.Date(2000, 1, 1, 0, 0, i, 0, time.UTC), "" // after all of x
		s.Apply(c, c.At)
	}
	return s.Shared()
}

// Changes returns what leads from was to x. Without a time, they are what a
// computer has when it joins.
func (x Shared) Changes(was Shared, at time.Time) []Change {
	now, then := x.all(), was.all()
	index := func(cs []Change) map[string]Change {
		m := map[string]Change{}
		for _, c := range cs {
			if k, _, ok := c.what(); ok {
				m[k] = c
			}
		}
		return m
	}
	has, had := index(now), index(then)
	var out []Change
	for _, c := range then {
		k, _, ok := c.what()
		if _, still := has[k]; ok && !still && c.Do != Setting {
			c.Do = opposite[c.Do]
			out = append(out, c)
		}
	}
	for _, c := range slices.Backward(now) { // the latest is first in lists
		k, _, ok := c.what()
		d, there := had[k]
		if ok && (!there || c.Do == Setting && !equal(*c.Suggestions, *d.Suggestions)) {
			out = append(out, c)
		}
	}
	for i := range out {
		out[i].ID, out[i].At = newID(), at.Add(time.Duration(i)*time.Microsecond)
		if at.IsZero() {
			out[i].At = time.Date(1990, 1, 1, 0, 0, i, 0, time.UTC)
		}
	}
	return out
}

func equal(x, y config.Suggestions) bool {
	a, _ := json.Marshal(x)
	b, _ := json.Marshal(y)
	return string(a) == string(b)
}

var opposite = map[string]string{Wish: Unwish, Hide: Unhide, Know: Unknow, Skip: Unskip, Station: DropStation}

func (x Shared) all() (out []Change) {
	for _, w := range x.Reactions.Wishes {
		out = append(out, Change{Do: Wish, Wish: &w})
	}
	for _, n := range x.Reactions.No {
		out = append(out, Change{Do: Hide, Name: n})
	}
	for _, n := range x.Reactions.Known {
		out = append(out, Change{Do: Know, Name: n})
	}
	for _, n := range x.Reactions.Releases {
		out = append(out, Change{Do: Skip, Name: n})
	}
	for _, s := range x.Stations {
		out = append(out, Change{Do: Station, Station: &s})
	}
	if x.Suggestions != nil {
		s := *x.Suggestions
		s.HandOver = nil // each computer has its own programs
		out = append(out, Change{Do: Setting, Suggestions: &s})
	}
	return out
}

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
