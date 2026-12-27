package ui

import (
	"context"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

const (
	lookTime = 2 * time.Minute  // for all of the week's tracks
	lookers  = 4                // tracks looked for at the same time
	handTime = 45 * time.Second // the command's own limit is shorter
)

// looked is which of the week's tracks are in a library.
type looked struct {
	found       map[string]music.Track // by the ID of the suggestion
	busy, again bool
	ready       bool // the last time worked, for the lists as they are
	next        time.Time
}

// handing is how handing suggestions over goes.
type handing struct {
	seq         int
	busy, again bool
	failed      bool
	next        time.Time // when it is tried again
}

type (
	lookedMsg struct {
		found map[string]music.Track
		err   error
	}
	handMsg   struct{ seq int }
	handedMsg struct{ err error }
)

func (a *App) every() time.Duration {
	if a.o.CheckEvery > 0 {
		return a.o.CheckEvery
	}
	return checkEvery
}

// look finds out which of the week's tracks are in a library: those owned,
// also on compilations, and those to try.
func (a *App) look() tea.Cmd {
	l := &a.looked
	if l.busy {
		l.again = true
		return nil
	}
	l.ready = false
	week := a.disc.lists.Week
	if len(week) == 0 {
		// Without a user name there is no list, but there may be wishes.
		l.found, l.ready = nil, !a.canDiscover() || !a.disc.made.IsZero() && a.disc.err == nil && a.disc.lists.Note == ""
		return a.handLater()
	}
	var libs []music.Library // first those owned
	own := a.mixed()
	for _, sh := range own {
		if sh.loading || sh.err != nil {
			return nil // comes back when it is read
		}
		libs = append(libs, sh.lib)
	}
	for _, sh := range a.shelves {
		if a.isApart(sh.name()) && sh.err == nil {
			libs = append(libs, sh.lib)
		}
	}
	l.busy = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookTime)
		defer cancel()
		m := lookedMsg{found: map[string]music.Track{}}
		var mu sync.Mutex
		var wg sync.WaitGroup
		turn := make(chan struct{}, lookers)
		for _, t := range week {
			wg.Go(func() {
				turn <- struct{}{}
				defer func() { <-turn }()
				at, ok, err := find(ctx, t, libs, len(own))
				mu.Lock()
				defer mu.Unlock()
				if ok {
					m.found[t.ID] = at
				}
				if err != nil {
					m.err = err
				}
			})
		}
		wg.Wait()
		return m
	}
}

// find looks for a track in libraries. Of these, the first must ones have to
// answer.
func find(ctx context.Context, t suggest.Track, libs []music.Library, must int) (music.Track, bool, error) {
	for i, l := range libs {
		// Servers differ in how they read a name, so the title alone is tried,
		// too.
		for _, text := range []string{t.Title + " " + t.Artist, t.Title} {
			ts, err := l.Search(ctx, text)
			if err != nil {
				if i < must {
					return music.Track{}, false, err
				}
				break
			}
			for _, x := range ts {
				if t.Is(x) {
					return x, true, nil
				}
			}
		}
	}
	return music.Track{}, false, nil
}

func (a *App) gotLook(m lookedMsg) tea.Cmd {
	l := &a.looked
	l.busy, l.ready, l.found = false, m.err == nil, m.found
	l.next = time.Now().Add(15 * a.every())
	a.showNew()
	a.showHome()
	if l.again {
		l.again = false
		return a.look()
	}
	return a.handLater()
}

// handLater hands suggestions over once nothing has changed for a moment.
func (a *App) handLater() tea.Cmd {
	if a.o.HandOver == nil || len(a.o.Config.Suggestions.HandOver) == 0 {
		return nil
	}
	a.handing.seq++
	seq := a.handing.seq
	return tea.Tick(a.every()/12, func(time.Time) tea.Msg { return handMsg{seq} })
}

// handAgain tries again what didn't work.
func (a *App) handAgain() tea.Cmd {
	switch now := time.Now(); {
	case !a.looked.ready && !a.looked.busy && now.After(a.looked.next) && len(a.disc.lists.Week) > 0:
		return a.look()
	case a.handing.failed && !a.handing.busy && now.After(a.handing.next):
		return a.handLater()
	}
	return nil
}

// hand gives the command everything. Until all is known, that waits: a list
// that is too short would look as if the user wanted no more.
func (a *App) hand(m handMsg) tea.Cmd {
	h := &a.handing
	if m.seq != h.seq || !a.looked.ready || a.looked.busy || a.disc.busy {
		return nil
	}
	if h.busy {
		h.again = true
		return nil
	}
	for _, sh := range a.mixed() {
		if sh.loading || sh.err != nil {
			return nil
		}
	}
	there := map[string]bool{}
	for id, t := range a.looked.found {
		there[id] = !a.isApart(t.Library)
	}
	monday := a.disc.lists.Monday
	if monday.IsZero() {
		monday = suggest.Monday(time.Now())
	}
	msg := suggest.NewMessage(monday, a.disc.lists.Week, a.o.Reactions, a.disc.owned, there)
	type tried struct {
		lib music.Library
		al  music.Album
	}
	var done []tried // albums to try that are owned by now
	for _, sh := range a.shelves {
		for _, al := range sh.albums {
			if a.isApart(sh.name()) && a.disc.owned.Album(al.Artist, al.Title) {
				done = append(done, tried{sh.lib, al})
			}
		}
	}
	h.busy = true
	command := a.o.Config.Suggestions.HandOver
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), handTime)
		defer cancel()
		for _, x := range done {
			ts, err := x.lib.Tracks(ctx, x.al.ID)
			if err != nil {
				return handedMsg{err}
			}
			for _, t := range ts {
				msg.Owned = append(msg.Owned, suggest.Song{Artist: t.Artist, Title: t.Title, Album: t.Album})
			}
		}
		return handedMsg{a.o.HandOver(ctx, command, msg)}
	}
}

func (a *App) handed(m handedMsg) tea.Cmd {
	h := &a.handing
	was := h.failed
	h.busy, h.failed = false, m.err != nil
	h.next = time.Now().Add(15 * a.every())
	var cmds []tea.Cmd
	if h.again {
		h.again = false
		cmds = append(cmds, a.handLater())
	}
	if h.failed && !was {
		cmds = append(cmds, a.say("The suggestions couldn't be handed over; idelia tries again later: "+m.err.Error(), true))
	}
	return tea.Batch(cmds...)
}
