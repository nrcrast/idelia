package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/hub"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

const syncLimit = 4 * time.Minute // the hub may have to make lists

// hubCopy is what a computer keeps of the hub.
type hubCopy struct {
	Shared  hub.Shared
	Waiting []hub.Change   `json:",omitempty"` // the hub doesn't have them yet
	Weeks   []week         `json:",omitempty"` // the same, from before it joined
	Made    time.Time      // the lists
	Lists   *suggest.Lists `json:",omitempty"`
}

// member is a computer that uses a hub.
type member struct {
	command []string
	path    string
	mirror  func(hub.Shared) // keeps the files that are used without a hub
	weeks   []week           // the lists from before it joined

	mu     sync.Mutex
	c      hubCopy
	broken error // why the copy can't be read
}

// join returns a member with its copy. The first time, that is what the
// computer has.
func join(command []string, path string, has hub.Shared, weeks []week, mirror func(hub.Shared)) *member {
	m := &member{command: command, path: path, mirror: mirror, weeks: weeks}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &m.c)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		first := has
		if first.Suggestions != nil {
			s := *first.Suggestions
			if s.HandOver = nil; reflect.DeepEqual(s, config.Suggestions{}) {
				first.Suggestions = nil // never changed, so it isn't a wish for the defaults
			}
		}
		m.c = hubCopy{Shared: has, Waiting: first.Changes(hub.Shared{}, time.Time{}), Weeks: weeks}
	case err != nil:
		m.broken = errors.New(path + " can't be read")
		m.c = hubCopy{Shared: has}
	}
	return m
}

func (m *member) keep() error {
	if m.broken != nil {
		return m.broken
	}
	b, err := json.Marshal(m.c)
	if err != nil {
		return err
	}
	if err := writeFile(m.path, b); err != nil {
		return err
	}
	m.mirror(m.c.Shared)
	return nil
}

func (m *member) shared() hub.Shared {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c.Shared
}

// change keeps what the user did, for the hub as well.
func (m *member) change(do func(*hub.Shared)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	x := m.c.Shared
	do(&x)
	m.c.Waiting = append(m.c.Waiting, x.Changes(m.c.Shared, time.Now())...)
	m.c.Shared = x
	return m.keep()
}

func (m *member) lists(context.Context, ui.Question) (suggest.Lists, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.c.Lists == nil {
		if this, _, _, _ := split(m.weeks, time.Now()); this != nil {
			return suggest.Lists{Monday: monday(time.Now()), Week: this.Tracks, Note: "The hub has no lists yet; this one is from before"}, nil
		}
		return suggest.Lists{}, errors.New("there are no lists from the hub yet")
	}
	return *m.c.Lists, nil
}

// sync sends the changes and gets what all computers share.
func (m *member) sync(ctx context.Context, again bool) (s ui.Synced, err error) {
	m.mu.Lock()
	if m.broken != nil {
		defer m.mu.Unlock()
		return s, m.broken
	}
	q := request{Version: hub.Version, Changes: slices.Clone(m.c.Waiting), Weeks: m.c.Weeks, Have: m.c.Made, Again: again}
	m.mu.Unlock()
	q.Computer, _ = os.Hostname()
	if q.Changes == nil {
		q.Changes = []hub.Change{}
	}
	in, err := json.Marshal(q)
	if err != nil {
		return s, err
	}
	out, err := runWith(ctx, syncLimit, m.command, append(in, '\n'))
	if err != nil {
		return s, err
	}
	var a reply
	if json.Unmarshal(out, &a) != nil || a.Version < 1 {
		return s, errors.New("its answer can't be read")
	}
	if a.Version > hub.Version {
		return s, errors.New("the hub's idelia is newer; update this one")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.c.Waiting = slices.DeleteFunc(m.c.Waiting, func(c hub.Change) bool { return slices.Contains(a.Done, c.ID) })
	m.c.Weeks = nil
	mine := m.c.Shared.Suggestions
	m.c.Shared = a.Shared.With(m.c.Waiting) // some may have come meanwhile
	if m.c.Shared.Suggestions == nil {
		m.c.Shared.Suggestions = mine
	}
	if a.Lists != nil {
		m.c.Lists, m.c.Made, s.Lists = a.Lists, a.Made, true
	}
	s.Note = music.Printable(a.Trouble)
	if len(a.Unknown) > 0 {
		s.Note = "The hub's idelia is older and doesn't understand everything; update it"
	}
	return s, m.keep()
}
