package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
)

const syncTime = 5 * time.Minute // for up to two requests of a minute

// Shared is what several devices share.
type Shared struct {
	// Sync sends what changed and gets the rest. again makes the lists anew.
	Sync func(ctx context.Context, again bool) (Synced, error)
	// Get returns what is shared, with the changes made here.
	Get func() share.Shared
	// Fetched returns how far programs are with what is wanted.
	Fetched func() []suggest.Fetched
}

// Synced is what a sync led to, besides what is shared.
type Synced struct {
	Lists bool   // there are new ones
	Note  string // what the server has trouble with
	// Making tells that there will be new ones soon.
	Making bool
}

// syncing is how that goes.
type syncing struct {
	seq         int
	busy, again bool
	anew        bool // the next one makes the lists anew
	failed      bool
	denied      bool // because this device has no access any more
	making      bool // the lists, there
	note        string
	next        time.Time
	soon        time.Time // while somebody looks at what is fetched
}

type (
	syncMsg   struct{ seq int }
	syncedMsg struct {
		from *Shared
		got  Synced
		err  error
	}
)

// syncLater syncs once nothing has changed for a moment.
func (a *App) syncLater() tea.Cmd {
	if a.o.Shared == nil {
		return nil
	}
	a.syncing.seq++
	seq := a.syncing.seq
	return tea.Tick(a.every()/12, func(time.Time) tea.Msg { return syncMsg{seq} })
}

// syncDue syncs if that was long ago, or sooner for the screen that shows how
// far things are.
func (a *App) syncDue() tea.Cmd {
	if a.o.Shared == nil || a.syncing.busy {
		return nil
	}
	due := a.syncing.next
	if a.tab == tabSuggestions {
		due = a.syncing.soon
	}
	if time.Now().Before(due) {
		return nil
	}
	return a.syncNow(false)
}

func (a *App) syncNow(anew bool) tea.Cmd {
	s := &a.syncing
	if a.o.Shared == nil {
		return nil
	}
	s.anew = s.anew || anew
	if s.busy {
		s.again = true
		return nil
	}
	s.busy, anew, s.anew = true, s.anew, false
	from := a.o.Shared
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), syncTime)
		defer cancel()
		got, err := from.Sync(ctx, anew)
		return syncedMsg{from, got, err}
	}
}

func (a *App) synced(m syncedMsg) tea.Cmd {
	if m.from != a.o.Shared {
		return nil // it isn't used any more
	}
	s := &a.syncing
	was, wasDenied := s.failed, s.denied
	s.busy, s.failed, s.denied, s.next = false, m.err != nil, errors.Is(m.err, api.ErrKey), time.Now().Add(15*a.every())
	s.soon = time.Now().Add(a.every() / 2)
	var cmds []tea.Cmd
	if s.again {
		s.again = false
		cmds = append(cmds, a.syncNow(false))
	}
	if m.err != nil {
		s.making = false // or nobody knows
		switch {
		case s.denied && wasDenied, !s.denied && was:
		case s.denied:
			cmds = append(cmds, a.say(capital(m.err.Error()), true))
		default:
			cmds = append(cmds, a.say("The idelia server can't be reached. idelia will try again: "+m.err.Error(), true))
		}
		return tea.Batch(cmds...)
	}
	if s.making = m.got.Making; s.making {
		cmds = append(cmds, a.syncLater())
	}
	x := a.o.Shared.Get()
	if len(share.Shared{Reactions: x.Reactions}.Changes(share.Shared{Reactions: a.o.Reactions}, time.Now())) > 0 { // in any order
		a.o.Reactions, a.disc.before = x.Reactions, nil // taking back would undo others' changes, too
	}
	a.o.Stations = x.Stations
	if x.Suggestions != nil {
		c := a.o.Config
		c.Suggestions = *x.Suggestions
		c.Suggestions.HandOver = a.o.Config.Suggestions.HandOver
		if fmt.Sprint(c.Suggestions) != fmt.Sprint(a.o.Config.Suggestions) {
			_, cmd := a.save(c)
			cmds = append(cmds, cmd)
		}
	}
	a.showNew()
	a.showHome()
	if m.got.Lists {
		cmds = append(cmds, a.discover(false))
	}
	// While lists are being made, it is about those before.
	if m.got.Note != s.note && !s.making {
		if s.note = m.got.Note; s.note != "" {
			cmds = append(cmds, a.say(s.note, true))
		}
	}
	return tea.Batch(cmds...)
}
