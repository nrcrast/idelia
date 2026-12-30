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
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

// sharedCopy is what a computer keeps of the server.
type sharedCopy struct {
	Shared  share.Shared
	Waiting []share.Change `json:",omitempty"` // the server doesn't have them yet
	Weeks   []week         `json:",omitempty"` // the same, from before it joined
	Made    time.Time      // the lists
	Lists   *suggest.Lists `json:",omitempty"`
	Server  string         `json:",omitempty"` // the ID of the one this is from
	New     bool           `json:",omitempty"` // it hasn't been synced yet
}

// member is a computer that uses a server.
type member struct {
	send   func(context.Context, share.Request) (share.Reply, error)
	path   string
	mirror func(share.Shared) // keeps the files that are used alone
	weeks  []week             // the lists from before it joined

	mu     sync.Mutex
	c      sharedCopy
	broken error // why the copy can't be read
}

// join returns a member with its copy. The first time, that is what the
// computer has.
func join(send func(context.Context, share.Request) (share.Reply, error), path string, has share.Shared, weeks []week, mirror func(share.Shared)) *member {
	m := &member{send: send, path: path, mirror: mirror, weeks: weeks}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &m.c)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m.c = sharedCopy{Shared: has, Waiting: joining(has), Weeks: weeks, New: true}
	case err != nil:
		m.broken = errors.New(path + " can't be read")
		m.c = sharedCopy{Shared: has}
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

func (m *member) shared() share.Shared {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c.Shared
}

// change keeps what the user did, for the server as well.
func (m *member) change(do func(*share.Shared)) error {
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
			return suggest.Lists{Monday: monday(time.Now()), Week: this.Tracks, Note: "The idelia server has no lists yet; this one is from before"}, nil
		}
		return suggest.Lists{}, errors.New("there are no lists from the idelia server yet")
	}
	return *m.c.Lists, nil
}

// sync sends the changes and gets what all computers share.
func (m *member) sync(ctx context.Context, again bool) (ui.Synced, error) {
	s, other, err := m.exchange(ctx, again)
	if err == nil && other {
		s, _, err = m.exchange(ctx, false)
	}
	return s, err
}

// exchange is one request with its answer. other tells that the answer is from
// another server than the copy: then it isn't used, and the next request has
// all that is here.
func (m *member) exchange(ctx context.Context, again bool) (s ui.Synced, other bool, err error) {
	m.mu.Lock()
	if m.broken != nil {
		defer m.mu.Unlock()
		return s, false, m.broken
	}
	q := share.Request{Version: share.Version, Changes: slices.Clone(m.c.Waiting), Weeks: m.c.Weeks, Have: m.c.Made, Again: again}
	m.mu.Unlock()
	q.Computer, _ = os.Hostname()
	if q.Changes == nil {
		q.Changes = []share.Change{}
	}
	a, err := m.send(ctx, q)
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
			m.c.Weeks = append(m.c.Weeks, week{Monday: m.c.Lists.Monday.Format(time.DateOnly), Tracks: m.c.Lists.Week})
		}
		return s, true, m.keep()
	}
	m.c.Waiting = slices.DeleteFunc(m.c.Waiting, func(c share.Change) bool { return slices.Contains(a.Done, c.ID) })
	m.c.Weeks = nil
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
