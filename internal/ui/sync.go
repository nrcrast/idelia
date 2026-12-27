package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/hub"
)

const syncTime = 5 * time.Minute // the command's own limit is shorter

// Hub is what several computers share.
type Hub struct {
	// Sync sends what changed and gets the rest. again makes the lists anew.
	Sync func(ctx context.Context, again bool) (Synced, error)
	// Shared returns what is shared, with the changes made here.
	Shared func() hub.Shared
}

// Synced is what a sync led to, besides Shared.
type Synced struct {
	Lists bool   // there are new ones
	Note  string // what the hub has trouble with
}

// syncing is how that goes.
type syncing struct {
	seq         int
	busy, again bool
	anew        bool // the next one makes the lists anew
	failed      bool
	note        string
	next        time.Time
}

type (
	syncMsg   struct{ seq int }
	syncedMsg struct {
		got Synced
		err error
	}
)

// syncLater syncs once nothing has changed for a moment.
func (a *App) syncLater() tea.Cmd {
	if a.o.Hub == nil {
		return nil
	}
	a.syncing.seq++
	seq := a.syncing.seq
	return tea.Tick(a.every()/12, func(time.Time) tea.Msg { return syncMsg{seq} })
}

// syncDue syncs if that was long ago.
func (a *App) syncDue() tea.Cmd {
	if a.o.Hub == nil || a.syncing.busy || time.Now().Before(a.syncing.next) {
		return nil
	}
	return a.syncNow(false)
}

func (a *App) syncNow(anew bool) tea.Cmd {
	s := &a.syncing
	if a.o.Hub == nil {
		return nil
	}
	s.anew = s.anew || anew
	if s.busy {
		s.again = true
		return nil
	}
	s.busy, anew, s.anew = true, s.anew, false
	do := a.o.Hub.Sync
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), syncTime)
		defer cancel()
		got, err := do(ctx, anew)
		return syncedMsg{got, err}
	}
}

func (a *App) synced(m syncedMsg) tea.Cmd {
	s := &a.syncing
	was := s.failed
	s.busy, s.failed, s.next = false, m.err != nil, time.Now().Add(15*a.every())
	var cmds []tea.Cmd
	if s.again {
		s.again = false
		cmds = append(cmds, a.syncNow(false))
	}
	if m.err != nil {
		if !was {
			cmds = append(cmds, a.say("The hub can't be reached; idelia tries again later: "+m.err.Error(), true))
		}
		return tea.Batch(cmds...)
	}
	x := a.o.Hub.Shared()
	if len(hub.Shared{Reactions: x.Reactions}.Changes(hub.Shared{Reactions: a.o.Reactions}, time.Now())) > 0 { // in any order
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
	if m.got.Note != s.note {
		if s.note = m.got.Note; s.note != "" {
			cmds = append(cmds, a.say(s.note, true))
		}
	}
	return tea.Batch(cmds...)
}
