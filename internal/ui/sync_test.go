package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/server/api"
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
