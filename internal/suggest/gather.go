package suggest

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	seeds      = 40 // artists of each list
	latelyDays = 90
	halfLife   = 30      // days after which a play in Lately counts half
	perSeed    = 30      // similar artists from ListenBrainz
	noise      = 1000    // listeners below which similarity says little
	resting    = 1 / 10. // of the plays, at most, are recent for a past favourite

	// Horizon is how many days back and ahead new releases are read.
	Horizon = 90
)

// Server is a library that knows similar artists.
type Server interface {
	ArtistIDs(ctx context.Context) (map[string]string, error)
	SimilarArtists(ctx context.Context, artistID string) ([]string, error)
}

// Sources is where Gather asks.
type Sources struct {
	ListenBrainz *listenbrainz.Client
	User         string
	Albums       []music.Album // that the user owns
	Servers      []Server
	Now          time.Time
}

// Gather asks for everything the lists are made from. The servers' part may
// be missing: warn tells why.
func Gather(ctx context.Context, s Sources) (d Data, warn, err error) {
	d = Data{Plays: map[string]int{}, Liked: map[string]int{}, Artists: map[string]Artist{}, Owned: map[string]bool{}, Titles: map[string]bool{}}
	for _, a := range s.Albums {
		d.Owned[music.Fold(a.Artist)] = true
		d.Titles[titleKey(a.Artist, a.Title)] = true
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// New releases don't depend on the rest, and take longest.
	var releases []listenbrainz.Release
	var failed error
	done := make(chan struct{})
	go func() {
		defer close(done)
		releases, failed = s.ListenBrainz.Releases(ctx, s.Now.AddDate(0, 0, -Horizon), s.Now.AddDate(0, 0, Horizon))
	}()
	defer func() { cancel(); <-done }()

	ids, err := d.taste(ctx, s)
	if err != nil {
		return d, nil, err
	}
	warn, err = d.votes(ctx, s, ids)
	if err != nil {
		return d, nil, err
	}
	<-done
	if failed != nil {
		return d, warn, failed
	}
	voted := map[string]bool{}
	for _, a := range d.Artists {
		voted[a.ID] = a.ID != ""
	}
	for _, r := range releases {
		if slices.ContainsFunc(r.ArtistIDs, func(id string) bool { return d.Liked[id] > 0 || voted[id] }) {
			d.Releases = append(d.Releases, r)
		}
	}
	return d, warn, nil
}

// taste fills in what the user played, and returns the IDs of the seeds.
func (d *Data) taste(ctx context.Context, s Sources) (map[string]string, error) {
	var (
		ever   []listenbrainz.Plays
		until  time.Time
		recent []listenbrainz.Listen
	)
	err := listenbrainz.Each(2, func(i int) (err error) {
		if i == 0 {
			ever, until, err = s.ListenBrainz.Artists(ctx, s.User)
		} else {
			recent, err = s.ListenBrainz.Listens(ctx, s.User, s.Now.AddDate(0, 0, -latelyDays))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	names, ids := map[string]string{}, map[string]string{}
	note := func(name, id string) string {
		k := music.Fold(name)
		if names[k] == "" {
			names[k] = name
		}
		if ids[k] == "" {
			ids[k] = id
		}
		return k
	}
	for _, a := range ever {
		d.Plays[note(a.Name, a.ID)] += a.Count
	}
	lately, all := map[string]int{}, map[string]int{}
	weight := map[string]float64{}
	for _, l := range recent {
		k := note(l.Artist, l.ArtistID)
		all[k]++
		if l.At.After(until) { // not counted there yet
			d.Plays[k]++
		}
		if !seasonal.MatchString(l.Release) && !seasonal.MatchString(l.Track) {
			lately[k]++
			weight[k] += math.Exp2(-s.Now.Sub(l.At).Hours() / 24 / halfLife)
		}
	}
	d.Lately = most(lately, weight, names)
	now := map[string]bool{}
	for _, x := range d.Lately {
		now[music.Fold(x.Name)] = true
	}
	past := map[string]int{}
	for k, n := range d.Plays {
		if !now[k] && float64(all[k]) < resting*float64(n) {
			past[k] = n
		}
		if n >= liked && ids[k] != "" {
			d.Liked[ids[k]] = n
		}
	}
	d.Past = most(past, nil, names)
	return ids, nil
}

// most returns the artists with the most weight, which is the number of plays
// if weight is nil.
func most(plays map[string]int, weight map[string]float64, names map[string]string) []Seed {
	var out []Seed
	for k, n := range plays {
		if k != "" && k != "various artists" && k != "unknown artist" {
			w := float64(n)
			if weight != nil {
				w = weight[k]
			}
			out = append(out, Seed{Name: names[k], Plays: n, Weight: w})
		}
	}
	slices.SortFunc(out, func(a, b Seed) int { return cmp.Or(cmp.Compare(b.Weight, a.Weight), strings.Compare(a.Name, b.Name)) })
	return out[:min(seeds, len(out))]
}

// votes asks for the artists similar to the seeds.
func (d *Data) votes(ctx context.Context, s Sources, ids map[string]string) (warn, err error) {
	var keys []string
	for _, l := range [][]Seed{d.Lately, d.Past} {
		for _, x := range l {
			if k := music.Fold(x.Name); !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	var mu sync.Mutex
	fromLB, fromServer := map[string][]listenbrainz.Similar{}, map[string][]string{}
	served := make(chan error, 1)
	go func() {
		var first error
		for _, sv := range s.Servers {
			there, err := sv.ArtistIDs(ctx)
			if err == nil {
				err = listenbrainz.Each(len(keys), func(i int) error {
					id := there[keys[i]]
					if id == "" {
						return nil
					}
					names, err := sv.SimilarArtists(ctx, id)
					mu.Lock()
					defer mu.Unlock()
					if len(fromServer[keys[i]]) == 0 { // one server's word is enough
						fromServer[keys[i]] = names
					}
					return err
				})
			}
			if err != nil && first == nil {
				first = err
			}
		}
		served <- first
	}()
	err = listenbrainz.Each(len(keys), func(i int) error {
		if ids[keys[i]] == "" {
			return nil
		}
		l, err := s.ListenBrainz.Similar(ctx, ids[keys[i]])
		mu.Lock()
		defer mu.Unlock()
		fromLB[keys[i]] = l
		return err
	})
	warn = <-served
	if err != nil {
		return warn, err
	}

	for _, l := range fromLB {
		for _, x := range l {
			if k := music.Fold(x.Name); k != "" && d.Artists[k].ID == "" {
				d.Artists[k] = Artist{Name: x.Name, ID: x.ID}
			}
		}
	}
	for _, l := range fromServer {
		for _, n := range l {
			if k := music.Fold(n); k != "" && d.Artists[k].Name == "" {
				d.Artists[k] = Artist{Name: n, ID: ids[k]} // known if the user played them
			}
		}
	}
	all := make([]string, 0, len(d.Artists))
	for _, a := range d.Artists {
		if a.ID != "" {
			all = append(all, a.ID)
		}
	}
	slices.Sort(all)
	users, err := s.ListenBrainz.Listeners(ctx, all)
	if err != nil {
		return warn, err
	}
	for k, a := range d.Artists {
		a.Listeners = users[a.ID]
		d.Artists[k] = a
	}

	similar := map[string][][]string{}
	for _, k := range keys {
		similar[k] = [][]string{folded(fromServer[k]), d.fair(fromLB[k])}
	}
	for _, l := range [][]Seed{d.Lately, d.Past} {
		for i := range l {
			l[i].Similar = similar[music.Fold(l[i].Name)]
		}
	}

	// Genres and links only for those that have a chance.
	var few []string
	for _, x := range d.score(Default, func(string) bool { return true }) {
		if x.ID != "" {
			few = append(few, x.ID)
		}
	}
	about, err := s.ListenBrainz.About(ctx, few)
	if err != nil {
		return warn, err
	}
	for k, a := range d.Artists {
		x := about[a.ID]
		a.Genres, a.Qobuz = x.Genres, x.Qobuz
		d.Artists[k] = a
	}
	return warn, nil
}

func folded(names []string) []string {
	var out []string
	for _, n := range names {
		if k := music.Fold(n); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// fair orders ListenBrainz's similar artists again: it favours those that
// everybody plays.
func (d *Data) fair(l []listenbrainz.Similar) []string {
	xs := fairly(l, func(x listenbrainz.Similar) int { return d.Artists[music.Fold(x.Name)].Listeners })
	var out []string
	for _, x := range xs[:min(perSeed, len(xs))] {
		out = append(out, music.Fold(x.Name))
	}
	return out
}

func fairly(l []listenbrainz.Similar, listeners func(listenbrainz.Similar) int) []listenbrainz.Similar {
	type scored struct {
		listenbrainz.Similar
		score float64
	}
	var xs []scored
	for _, x := range l {
		if n := listeners(x); n >= noise {
			xs = append(xs, scored{x, x.Score / math.Sqrt(float64(n))})
		}
	}
	slices.SortFunc(xs, func(a, b scored) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(music.Fold(a.Name), music.Fold(b.Name)))
	})
	out := make([]listenbrainz.Similar, len(xs))
	for i, x := range xs {
		out[i] = x.Similar
	}
	return out
}

// Similar returns the names of the artists that ListenBrainz knows as similar
// to one, by its MusicBrainz ID, best first.
func Similar(ctx context.Context, c *listenbrainz.Client, mbid string) ([]string, error) {
	l, err := c.Similar(ctx, mbid)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(l))
	for i, x := range l {
		ids[i] = x.ID
	}
	users, err := c.Listeners(ctx, ids)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, x := range fairly(l, func(x listenbrainz.Similar) int { return users[x.ID] }) {
		out = append(out, x.Name)
	}
	return out, nil
}
