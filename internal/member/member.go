// Package member is a device's side of an idelia server: a copy of what is
// shared, changes that wait, and syncing. It works in browsers, too.
package member

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

// Copy is what a device keeps of the server.
type Copy struct {
	Shared  share.Shared
	Waiting []share.Change    `json:",omitempty"` // the server doesn't have them yet
	Weeks   []suggest.Week    `json:",omitempty"` // the same, from before it joined
	Made    time.Time         // the lists
	Lists   *suggest.Lists    `json:",omitempty"`
	Server  string            `json:",omitempty"` // the ID of the one this is from
	New     bool              `json:",omitempty"` // it hasn't been synced yet
	Fetched []suggest.Fetched `json:",omitempty"`
}

// Store keeps the copy. Load returns fs.ErrNotExist if there is none.
type Store interface {
	Load() ([]byte, error)
	Save([]byte) error
}

// Options configures Join.
type Options struct {
	Send  func(context.Context, share.Request) (share.Reply, error)
	Store Store
	Name  string             // the device's
	Has   share.Shared       // what the device has, for the first time
	Weeks []suggest.Week     // the lists from before it joined
	Keep  func(share.Shared) // also keeps it where it is used alone; may be nil
}

// Member is a device that uses a server.
type Member struct {
	o Options

	mu     sync.Mutex
	closed bool
	c      Copy
	broken error // why the copy can't be read
}

// Join returns a member with its copy. The first time, that is what the
// device has.
func Join(o Options) *Member {
	m := &Member{o: o}
	b, err := o.Store.Load()
	if err == nil {
		err = json.Unmarshal(b, &m.c)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m.c = Copy{Shared: o.Has, Waiting: joining(o.Has), Weeks: o.Weeks, New: true}
	case err != nil:
		m.broken = errors.New("the copy of what your devices share can't be read")
		m.c = Copy{Shared: o.Has}
	}
	return m
}

// joining returns the changes that add what a computer has.
func joining(has share.Shared) []share.Change {
	if has.Suggestions != nil {
		s := *has.Suggestions
		if s.HandOver = nil; reflect.DeepEqual(s, config.Suggestions{}) {
			has.Suggestions = nil // never changed, so it isn't a wish for the defaults
		}
	}
	return has.Changes(share.Shared{}, time.Time{})
}

// Close ends it. A sync that is still under way keeps nothing then.
func (m *Member) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
}

func (m *Member) keep() error {
	if m.closed {
		return nil
	}
	if m.broken != nil {
		return m.broken
	}
	b, err := json.Marshal(m.c)
	if err != nil {
		return err
	}
	if err := m.o.Store.Save(b); err != nil {
		return err
	}
	if m.o.Keep != nil {
		m.o.Keep(m.c.Shared)
	}
	return nil
}

// Shared returns what is shared, with the changes made here.
func (m *Member) Shared() share.Shared {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c.Shared
}

// Change keeps what the user did, for the server as well.
func (m *Member) Change(do func(*share.Shared)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	x := m.c.Shared
	do(&x)
	m.c.Waiting = append(m.c.Waiting, x.Changes(m.c.Shared, time.Now())...)
	m.c.Shared = x
	return m.keep()
}

// Lists returns the server's lists of new music.
func (m *Member) Lists(context.Context, ui.Question) (suggest.Lists, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.c.Lists == nil {
		monday := suggest.Monday(time.Now())
		for _, w := range m.o.Weeks {
			if w.Monday == monday.Format(time.DateOnly) {
				return suggest.Lists{Monday: monday, Week: w.Tracks, Note: "The idelia server has no lists yet; this one is from before"}, nil
			}
		}
		return suggest.Lists{}, errors.New("there are no lists from the idelia server yet")
	}
	return *m.c.Lists, nil
}

// Fetched returns how far programs are with what is wanted.
func (m *Member) Fetched() []suggest.Fetched {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c.Fetched
}

// Sync sends the changes and gets what all computers share.
func (m *Member) Sync(ctx context.Context, again bool) (ui.Synced, error) {
	s, other, err := m.exchange(ctx, again)
	if err == nil && other {
		s, _, err = m.exchange(ctx, false)
	}
	return s, err
}

// exchange is one request with its answer. other tells that the answer is from
// another server than the copy: then it isn't used, and the next request has
// all that is here.
func (m *Member) exchange(ctx context.Context, again bool) (s ui.Synced, other bool, err error) {
	m.mu.Lock()
	if m.broken != nil {
		defer m.mu.Unlock()
		return s, false, m.broken
	}
	q := share.Request{Version: share.Version, Changes: slices.Clone(m.c.Waiting), Weeks: m.c.Weeks, Have: m.c.Made, Again: again}
	m.mu.Unlock()
	q.Computer = m.o.Name
	if q.Changes == nil {
		q.Changes = []share.Change{}
	}
	a, err := m.o.Send(ctx, q)
	switch {
	case err != nil:
		return s, false, err
	case a.Version < 1:
		return s, false, errors.New("its answer can't be read")
	case a.Version > share.Version:
		return s, false, errors.New("the idelia server is newer; update idelia here")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	other = a.Server != m.c.Server && !m.c.New
	m.c.Server, m.c.New = a.Server, false
	if other {
		m.c.Waiting = append(joining(m.c.Shared), m.c.Waiting...)
		if m.c.Lists != nil { // so that its songs don't come again
			m.c.Weeks = append(m.c.Weeks, suggest.Week{Monday: m.c.Lists.Monday.Format(time.DateOnly), Tracks: m.c.Lists.Week})
		}
		return s, true, m.keep()
	}
	m.c.Waiting = slices.DeleteFunc(m.c.Waiting, func(c share.Change) bool { return slices.Contains(a.Done, c.ID) })
	m.c.Weeks, m.c.Fetched = nil, a.Fetched
	mine := m.c.Shared.Suggestions
	m.c.Shared = a.Shared.With(m.c.Waiting) // some may have come meanwhile
	if m.c.Shared.Suggestions == nil {
		m.c.Shared.Suggestions = mine
	}
	if a.Lists != nil {
		m.c.Lists, m.c.Made, s.Lists = a.Lists, a.Made, true
	}
	s.Note, s.Making = music.Printable(a.Trouble), a.Making
	if len(a.Unknown) > 0 {
		s.Note = "The idelia server is older and doesn't understand everything; update it"
	}
	return s, false, m.keep()
}

// Share makes the screens use the server.
func (m *Member) Share(s *ui.Sharing) {
	alone := s.Save
	s.Reactions, s.Stations = m.Shared().Reactions, m.Shared().Stations
	s.Discover, s.Shared, s.HandOver = m.Lists, &ui.Shared{Sync: m.Sync, Get: m.Shared, Fetched: m.Fetched}, nil // the server makes the lists
	s.SaveReactions = func(r suggest.Reactions) error { return m.Change(func(x *share.Shared) { x.Reactions = r }) }
	s.SaveStations = func(ss []music.Station) error { return m.Change(func(x *share.Shared) { x.Stations = ss }) }
	s.Save = func(c config.Config) error {
		if err := alone(c); err != nil {
			return err
		}
		return m.Change(func(x *share.Shared) { x.Suggestions = &c.Suggestions })
	}
}
