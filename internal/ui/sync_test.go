package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
)

// A device that was away hears that it lost its access, and doesn't go on
// waiting for lists.
func TestSyncFails(t *testing.T) {
	a := &App{}
	a.o.Shared = &Shared{}
	a.syncing.making = true
	hears := func(err error) string {
		a.notice = ""
		a.synced(syncedMsg{from: a.o.Shared, err: err})
		return a.notice
	}
	if m := hears(errors.New("no route")); !strings.Contains(m, "can't be reached") || a.syncing.making {
		t.Errorf("%q, making: %v", m, a.syncing.making)
	}
	if m := hears(errors.New("no route")); m != "" {
		t.Errorf("twice: %q", m)
	}
	if m := hears(api.ErrKey); !strings.Contains(m, "pair it again") {
		t.Errorf("denied: %q", m)
	}
	if m := hears(api.ErrKey); m != "" {
		t.Errorf("twice: %q", m)
	}
}

// silent is a player that plays nothing.
type silent struct{ Player }

func (silent) State() player.State { return player.State{} }

// Why there were no lists isn't news while new ones are being made.
func TestOldTrouble(t *testing.T) {
	a := &App{player: silent{}}
	a.o.Shared = &Shared{Get: func() share.Shared { return share.Shared{} }}
	got := func(s Synced) string {
		a.notice = ""
		a.synced(syncedMsg{from: a.o.Shared, got: s})
		return a.notice
	}
	if m := got(Synced{Making: true, Note: "no libraries yet"}); m != "" {
		t.Errorf("while making: %q", m)
	}
	if m := got(Synced{Note: "no libraries yet"}); m == "" {
		t.Error("nothing afterwards")
	}
}
