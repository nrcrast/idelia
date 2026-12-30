package ui

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/radio"
)

const (
	trackRest  = 200 // tracks until one may return
	stationMax = 30 * time.Second
	outsideMax = 10 * time.Second // for a service outside, which is only nice to have
)

// knower is a library that knows similar artists.
type knower interface {
	ArtistIDs(ctx context.Context) (map[string]string, error)
	// ArtistInfo returns the artist's MusicBrainz ID, if known, and the names
	// of similar ones, best first.
	ArtistInfo(ctx context.Context, id string) (mbid string, similar []string, err error)
}

// station is the artists of a radio.
type station struct {
	of      music.Station
	artists []radio.Artist
	news    string // to tell once
}

// radioMsg has the track that a radio starts with.
type radioMsg struct {
	wish  int
	track music.Track
	from  []string
	like  string
	err   error
}

// radio plays music like what is under the cursor, or else like what plays.
func (a *App) radio() tea.Cmd {
	var x any
	if a.onAlbums() && a.pane == paneAlbums {
		x = a.under()
	} else if r, ok := a.focused().Current(); ok {
		x = dataOf(r)
	}
	switch x := x.(type) {
	case music.Track:
		return a.radioFrom(x)
	case music.Album:
		return a.radioOf([]music.Album{x}, "")
	case music.Artist:
		return a.radioOf(a.albumsBy(x.ID), x.Name)
	case newRow:
		return a.say("A radio needs an artist from your library", false)
	case music.Station:
		return a.playStation(x)
	}
	return a.radioLikeThis()
}

// radioLikeThis goes on with music like what plays.
func (a *App) radioLikeThis() tea.Cmd {
	s := a.player.State()
	if s.Count == 0 {
		return a.say("Radio starts from an artist, an album or a track", false)
	}
	return a.radioFrom(s.Track)
}

// artistOf returns the artist for music like a track: that of its album, as a
// track's may name guests.
func (a *App) artistOf(t music.Track) string {
	if al, ok := a.albumWith(t); ok && music.ArtistID(al.Artist) != music.ArtistID("Various Artists") {
		return al.Artist
	}
	return t.Artist
}

// radioFrom starts with a track. If it plays already, it goes on.
func (a *App) radioFrom(t music.Track) tea.Cmd {
	wish := a.newWish()
	return a.gotRadio(radioMsg{wish: wish, track: t, from: a.viewNames(), like: a.artistOf(t)})
}

// radioOf starts with any track of the albums. like is empty if it depends on
// the track.
func (a *App) radioOf(as []music.Album, like string) tea.Cmd {
	if len(as) == 0 {
		return nil
	}
	al := as[rand.IntN(len(as))]
	wish, libs, prefer, from, least := a.newWish(), a.libraries(), a.prefer(), a.viewNames(), a.shortest()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), stationMax)
		defer cancel()
		m := radioMsg{wish: wish, from: from, like: like}
		ts, _, err := music.Pick(ctx, libs, al.Copies, prefer)
		if long := longer(ts, least); len(long) > 0 {
			ts = long
		}
		if len(ts) == 0 {
			m.err = errors.Join(err, errors.New("there are no tracks in "+al.Title))
			return m
		}
		m.track = ts[rand.IntN(len(ts))]
		return m
	}
}

func longer(ts []music.Track, least time.Duration) []music.Track {
	return slices.DeleteFunc(slices.Clone(ts), func(t music.Track) bool { return t.Length > 0 && t.Length < least })
}

func (a *App) gotRadio(m radioMsg) tea.Cmd {
	if m.wish != a.wish {
		return nil
	}
	a.begun = a.wish
	if m.err != nil {
		return a.say("Can't start a radio: "+m.err.Error(), true)
	}
	if m.like == "" {
		m.like = a.artistOf(m.track)
	}
	a.mixAt = -1
	a.station = station{}
	s := a.player.State()
	if s.Playing && s.Track.ID == m.track.ID && s.Track.Library == m.track.Library {
		a.player.Follow(player.Mix{Libraries: m.from, Station: music.Station{Like: m.like}})
	} else if err := a.player.PlayMix(a.withTwins([]music.Track{m.track}), player.Mix{Libraries: m.from, Station: music.Station{Like: m.like}}); err != nil {
		return a.say(err.Error(), true)
	}
	return tea.Batch(a.say("Looking for music like "+m.like+"…", false), a.moreMix(a.player.State()))
}

// drawStation chooses the next n tracks of a station.
func (a *App) drawStation(from []string, of music.Station, n int, first bool, had []music.Track) tea.Cmd {
	var lists []music.List
	var servers []knower
	for _, sh := range a.shelves {
		if slices.Contains(from, sh.name()) {
			lists = append(lists, music.List{Library: sh.name(), Albums: sh.albums})
		}
		if k, ok := sh.lib.(knower); ok && (slices.Contains(from, sh.name()) || slices.Contains(a.mixed(), sh)) {
			servers = append(servers, k)
		}
	}
	st := a.station
	if st.of != of {
		st = station{of: of}
	}
	st.news = ""
	wish, libs, prefer, least, outside := a.wish, a.libraries(), a.prefer(), a.shortest(), a.o.Similar
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), stationMax)
		defer cancel()
		m := mixMsg{wish: wish, first: first, from: from, of: of}
		albums := map[string][]music.Album{}
		all := music.Merge(lists...)
		var groups map[string][]string
		if of.Genre != "" {
			groups = music.Genres(all)
		}
		for _, al := range all {
			if of.Genre != "" && !of.Has(al, groups[al.ID]) {
				continue
			}
			k := music.ArtistID(al.Artist)
			albums[k] = append(albums[k], al)
		}
		switch {
		case of.Genre != "": // new albums count, too
			st.artists = weigh(albums)
		case len(st.artists) == 0:
			if m.err = st.find(ctx, servers, outside, func(k string) bool { return len(albums[k]) > 0 }); m.err != nil {
				return m
			}
		}
		m.station = st
		m.tracks, m.err = pickRadio(ctx, n, st.artists, albums, had, least, func(al music.Album) ([]music.Track, error) {
			ts, _, err := music.Pick(ctx, libs, al.Copies, prefer)
			return ts, err
		})
		return m
	}
}

// find asks who is similar to the artist of the station.
func (st *station) find(ctx context.Context, servers []knower, outside func(context.Context, string) ([]string, error), has func(string) bool) error {
	var l radio.Lists
	var failed error
	missing := ""
	found := false
	for _, sv := range servers {
		ids, err := sv.ArtistIDs(ctx)
		if err != nil {
			failed = err
			continue
		}
		id := ids[music.Fold(st.of.Like)]
		if id == "" {
			continue
		}
		mbid, names, err := sv.ArtistInfo(ctx, id)
		if err != nil {
			failed = err
			continue
		}
		found = true
		l.Server = names
		if mbid != "" && outside != nil {
			short, cancel := context.WithTimeout(ctx, outsideMax)
			l.ListenBrainz, err = outside(short, mbid)
			cancel()
			if err != nil {
				missing = "; ListenBrainz didn't answer"
			}
		}
		st.artists = radio.Artists(st.of.Like, l, has)
		if len(st.artists) <= radio.Enough {
			for _, ar := range st.artists[min(1, len(st.artists)):] {
				for name, id := range ids {
					if music.ArtistID(name) == ar.Key {
						if _, names, err := sv.ArtistInfo(ctx, id); err == nil {
							l.Further = append(l.Further, names)
						}
						break
					}
				}
			}
			st.artists = radio.Artists(st.of.Like, l, has)
		}
		break
	}
	if !found {
		if failed != nil {
			return failed
		}
		return fmt.Errorf("no server here knows %s", st.of.Like)
	}
	switch n := len(st.artists) - 1; {
	case n <= 0:
		st.news = "You have nothing by artists known to be similar to " + st.of.Like + missing
	default:
		st.news = "Radio like " + st.of.Like + ", with " + plural(n, "similar artist") + " of yours" + missing
	}
	return nil
}

// pickRadio chooses n tracks by the artists, following those in had.
func pickRadio(ctx context.Context, n int, as []radio.Artist, albums map[string][]music.Album, had []music.Track, least time.Duration, read func(music.Album) ([]music.Track, error)) ([]music.Track, error) {
	all := 0
	for _, ar := range as {
		for _, al := range albums[ar.Key] {
			all += al.Tracks
		}
	}
	// In a small station, tracks have to return sooner.
	played := had[max(len(had)-min(trackRest, all/2), 0):]
	seen := map[string]bool{}
	by := map[music.Copy]string{} // the albums' artists, as tracks may name all members
	for k, as := range albums {
		for _, al := range as {
			for _, c := range al.Copies {
				by[c] = k
			}
		}
	}
	var before []string
	for _, t := range played {
		seen[t.Key()] = true
	}
	for _, t := range had[max(len(had)-10, 0):] {
		who := by[albumOf(t)]
		if who == "" {
			who = music.ArtistID(t.Artist)
		}
		before = append(before, who)
	}
	known := map[string][]music.Track{}
	var out []music.Track
	var failed error
	for range n * 6 { // some draws don't lead to a track
		if len(out) == n || ctx.Err() != nil {
			break
		}
		who := radio.Next(as, before)
		if who == "" {
			break
		}
		al := oneOf(albums[who])
		ts, ok := known[al.ID]
		if !ok {
			var err error
			if ts, err = read(al); err != nil {
				failed = err
			}
			ts = longer(ts, least)
			known[al.ID] = ts
		}
		ts = slices.DeleteFunc(slices.Clone(ts), func(t music.Track) bool { return seen[t.Key()] })
		if len(ts) == 0 {
			continue
		}
		t := ts[rand.IntN(len(ts))]
		seen[t.Key()] = true
		before = append(before, who)
		out = append(out, t)
	}
	if len(out) > 0 {
		return out, nil
	}
	return nil, failed
}

// oneOf returns any of the albums, long ones more often.
func oneOf(as []music.Album) music.Album {
	all := 0
	for _, al := range as {
		all += max(al.Tracks, 1)
	}
	at := rand.IntN(all)
	for _, al := range as {
		if at -= max(al.Tracks, 1); at < 0 {
			return al
		}
	}
	return as[0]
}
