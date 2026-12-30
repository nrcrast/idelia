package ui

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
)

const (
	mostDrawn  = 500 // that a server gives at once
	mostAtOnce = 200 // tracks that the config file can ask for
)

// batch is how many tracks a shuffle of whole libraries or a radio adds at a
// time.
func (a *App) batch() int { return within(a.o.Config.MixBatch, 50) }

// ahead is how many tracks there are at least after the current one.
func (a *App) ahead() int { return within(a.o.Config.MixAhead, 25) }

func within(n, normal int) int {
	if n <= 0 {
		return normal
	}
	return min(n, mostAtOnce)
}

// randomer is a library that can choose tracks by chance.
type randomer interface {
	Random(ctx context.Context, n int) ([]music.Track, error)
}

// mixMsg has more tracks for a shuffle of whole libraries.
type mixMsg struct {
	wish   int
	first  bool // it starts the music
	from   []string
	of     music.Station // that plays, if it isn't everything
	tracks []music.Track
	// station is what a station plays from.
	station station
	err     error // some library can't be read
}

// shuffleAll plays all music of the view in any order.
func (a *App) shuffleAll() tea.Cmd {
	var from []string
	for _, sh := range a.view() {
		from = append(from, sh.name())
	}
	a.newWish()
	return tea.Batch(a.say("Shuffling "+strings.Join(from, " + ")+"…", false), a.draw(from, max(a.batch(), a.ahead()+1), true, nil))
}

// moreMix adds tracks to a shuffle of whole libraries before it runs out. It
// tries once with each track that plays.
func (a *App) moreMix(s player.State) tea.Cmd {
	left := s.Count - s.Index - 1
	if len(s.Mix.Libraries) == 0 || !s.Playing || left >= a.ahead() || a.mixing || a.mixAt == s.Index {
		return nil
	}
	// A radio or station chooses among the albums, so these have to be known.
	if s.Mix.Is() {
		for _, sh := range a.shelves {
			if sh.loading && (left > 0 || len(sh.albums) == 0) && slices.Contains(s.Mix.Libraries, sh.name()) {
				return nil // asked again soon, as the music goes on
			}
		}
	}
	a.mixing, a.mixAt = true, s.Index
	n := max(a.batch(), a.ahead()-left)
	if s.Mix.Is() {
		return a.drawStation(s.Mix.Libraries, s.Mix.Station, n, false, a.player.Queue())
	}
	return a.draw(s.Mix.Libraries, n, false, a.player.Queue())
}

// draw chooses n tracks from libraries: from each as often as it has tracks. It
// leaves out those in had.
func (a *App) draw(from []string, n int, first bool, had []music.Track) tea.Cmd {
	type source struct {
		lib    music.Library
		weight int
	}
	var in []source
	copies := map[music.Copy][]music.Copy{} // of albums that are there several times
	for _, sh := range a.shelves {
		if !slices.Contains(from, sh.name()) {
			continue
		}
		src := source{lib: sh.lib, weight: 1}
		for _, al := range sh.albums {
			src.weight += al.Tracks
		}
		in = append(in, src)
	}
	for _, al := range a.albums {
		if len(al.Copies) > 1 {
			for _, c := range al.Copies {
				copies[c] = al.Copies
			}
		}
	}
	wish, libs, prefer, least := a.wish, a.libraries(), a.prefer(), a.shortest()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		m := mixMsg{wish: wish, first: first, from: from}
		drawn := make([][]music.Track, len(in))
		errs := make([]error, len(in))
		var wg sync.WaitGroup
		for i, src := range in {
			wg.Go(func() {
				if l, ok := src.lib.(randomer); ok {
					drawn[i], errs[i] = l.Random(ctx, min(4*n, mostDrawn)) // some won't do
				}
			})
		}
		wg.Wait()
		m.err = errors.Join(errs...)

		seen := map[string]bool{}
		for _, t := range had {
			seen[t.Key()] = true
		}
		for len(m.tracks) < n {
			total := 0
			for i, src := range in {
				if len(drawn[i]) > 0 {
					total += src.weight
				}
			}
			if total == 0 {
				break // that is all there is
			}
			at := rand.IntN(total)
			for i, src := range in {
				if len(drawn[i]) == 0 {
					continue
				}
				if at -= src.weight; at >= 0 {
					continue
				}
				t := drawn[i][0]
				drawn[i] = drawn[i][1:]
				if short := t.Length > 0 && t.Length < least; !short && !seen[t.Key()] {
					seen[t.Key()] = true
					m.tracks = append(m.tracks, better(ctx, t, copies, libs, prefer))
				}
				break
			}
		}
		last := ""
		if len(had) > 0 {
			last = had[len(had)-1].Artist
		}
		m.tracks = music.Spread(m.tracks, last)
		return m
	}
}

// better returns the same track of the copy that the user prefers.
func better(ctx context.Context, t music.Track, copies map[music.Copy][]music.Copy, libs map[string]music.Library, prefer music.Prefer) music.Track {
	cs := copies[music.Copy{Library: t.Library, ID: t.AlbumID}]
	if len(cs) == 0 {
		return t
	}
	ts, _, err := music.Pick(ctx, libs, cs, prefer)
	if err != nil {
		return t
	}
	if i := music.SameTrack(t, ts); i >= 0 {
		return ts[i]
	}
	return t
}

func (a *App) gotMix(m mixMsg) tea.Cmd {
	if !m.first {
		a.mixing = false
	}
	if m.wish != a.wish {
		a.mixAt = -1 // look again
		return nil
	}
	ts := a.withTwins(m.tracks)
	switch {
	case m.of.Is():
		if m.station.of.Is() {
			a.station = m.station
		}
		switch {
		case !m.first:
			a.player.Extend(ts)
		case len(ts) > 0:
			a.mixAt = -1
			a.begun = a.wish
			if err := a.player.PlayMix(ts, player.Mix{Libraries: m.from, Station: m.of}); err != nil {
				return a.say(err.Error(), true)
			}
		case m.err == nil:
			return a.say("There is nothing to play for "+m.of.Name(), true)
		}
		switch {
		case m.err != nil:
			what := "station"
			if m.of.Like != "" {
				what = "radio"
			}
			return a.say("The "+what+" can't go on: "+m.err.Error(), true)
		case m.station.news != "":
			return a.say(m.station.news, false)
		}
		return nil
	case !m.first:
		a.player.Extend(ts)
		return nil // if a library is gone, the others go on
	case len(ts) == 0 && m.err != nil:
		return a.say("Can't shuffle: "+strings.ReplaceAll(m.err.Error(), "\n", "; "), true)
	case len(ts) == 0:
		return a.say("There is no music to shuffle", true)
	}
	a.mixAt = -1
	a.begun = a.wish
	if err := a.player.PlayMix(ts, player.Mix{Libraries: m.from}); err != nil {
		return a.say(err.Error(), true)
	}
	if m.err != nil {
		return a.say("Not everything can be read: "+strings.ReplaceAll(m.err.Error(), "\n", "; "), true)
	}
	return nil
}
