package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/hub"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

const (
	hubLimit  = 10 * time.Minute // for all that a command does
	mostInput = 16 << 20
)

const hubHelp = `idelia hub keeps what your computers share: wishes, what you said about
suggestions, stations, and the week's list. It runs on a computer that is
always on; docs/hub.md tells how to set it up.

  idelia hub run    makes the lists, for a scheduled task once a day
  idelia hub sync   reads a computer's changes; idelia starts it over SSH
`

// HubOptions configures Hub.
type HubOptions struct {
	ConfigPath   string
	StateDir     string // default: idelia in the user's state folder
	CacheDir     string // default: idelia in the user's cache folder
	Version      string
	ListenBrainz *listenbrainz.Client // default: the public service
	Now          func() time.Time     // default: time.Now
	In           io.Reader
	Out          io.Writer
}

// request is what a computer sends.
type request struct {
	Version  int          `json:"version"`
	Computer string       `json:"computer"`
	Changes  []hub.Change `json:"changes"`
	// Weeks are the lists it made before it joined.
	Weeks []week    `json:"weeks,omitempty"`
	Have  time.Time `json:"have,omitzero"`   // when the lists it has were made
	Again bool      `json:"again,omitempty"` // make them now
}

// reply is what the hub answers.
type reply struct {
	Version int            `json:"version"`
	Done    []string       `json:"done"`
	Unknown []string       `json:"unknown,omitempty"` // changes from a newer idelia
	Shared  hub.Shared     `json:"shared"`
	Made    time.Time      `json:"made,omitzero"`
	Lists   *suggest.Lists `json:"lists,omitempty"` // if the computer has others
	Trouble string         `json:"trouble,omitempty"`
}

// hubFile is all that the hub keeps, besides the lists of earlier weeks.
type hubFile struct {
	Version int
	State   hub.State
	Weeks   []week `json:",omitempty"` // of joined computers, until the next lists
	Made    time.Time
	Lists   *suggest.Lists  `json:",omitempty"`
	There   map[string]bool `json:",omitempty"` // IDs of the week's tracks that are owned
	NoLists string          `json:",omitempty"` // why the last ones couldn't be made
	NoHand  string          `json:",omitempty"` // and handed over
}

// Hub runs "idelia hub" with its arguments.
func Hub(ctx context.Context, o HubOptions, args []string) error {
	var err error
	if o.StateDir == "" {
		if o.StateDir, err = statePath(""); err != nil {
			return err
		}
	}
	if o.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		o.CacheDir = filepath.Join(dir, "idelia")
	}
	if o.ListenBrainz == nil {
		o.ListenBrainz = listenbrainz.New(o.Version)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	ctx, cancel := context.WithTimeout(ctx, hubLimit)
	defer cancel()
	switch strings.Join(args, " ") {
	case "sync":
		return o.sync(ctx)
	case "run":
		return o.run(ctx)
	case "", "help", "-h", "--help":
		_, err := io.WriteString(o.Out, hubHelp)
		return err
	}
	return fmt.Errorf("there is no idelia hub %q; there are run and sync", strings.Join(args, " "))
}

func (o HubOptions) path(name string) string { return filepath.Join(o.StateDir, name) }

// locked runs f while no other process does so with the same name. The system
// lets go of the lock if this one dies.
func (o HubOptions) locked(ctx context.Context, name string, f func() error) error {
	if err := os.MkdirAll(o.StateDir, 0o700); err != nil {
		return err
	}
	l, err := os.OpenFile(o.path(name), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer l.Close()
	for {
		err := syscall.Flock(int(l.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f()
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("the hub is busy")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (o HubOptions) load() (hubFile, error) {
	f := hubFile{Version: hub.Version, State: hub.State{}}
	b, err := os.ReadFile(o.path("hub.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		return f, fmt.Errorf("what the hub keeps can't be read: %w", err)
	}
	if f.Version > hub.Version {
		return f, errors.New("the hub's file is from a newer idelia; update the hub")
	}
	if f.State == nil {
		f.State = hub.State{}
	}
	return f, nil
}

// update changes what the hub keeps. Nobody else does at the same time.
func (o HubOptions) update(ctx context.Context, change func(*hubFile)) (f hubFile, err error) {
	err = o.locked(ctx, "hub.lock", func() error {
		if f, err = o.load(); err != nil {
			return err
		}
		change(&f)
		f.State.Prune(o.Now())
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		return writeFile(o.path("hub.json"), b)
	})
	return f, err
}

func (o HubOptions) sync(ctx context.Context) error {
	var q request
	b, err := io.ReadAll(io.LimitReader(o.In, mostInput+1))
	switch {
	case err != nil:
		return err
	case len(b) > mostInput:
		return errors.New("the message is too long")
	case json.Unmarshal(b, &q) != nil || q.Version < 1:
		return errors.New("this isn't a message from idelia")
	case q.Version > hub.Version:
		return errors.New("this computer's idelia is newer than the hub's; update the hub")
	}
	a := reply{Version: hub.Version, Done: []string{}}
	changed, tuned := false, false
	f, err := o.update(ctx, func(f *hubFile) {
		for _, c := range q.Changes {
			known, did := f.State.Apply(c, o.Now())
			if !known {
				a.Unknown = append(a.Unknown, c.ID)
				continue
			}
			a.Done = append(a.Done, c.ID)
			changed = changed || did
			tuned = tuned || did && c.Do == hub.Setting
		}
		f.Weeks = append(f.Weeks, q.Weeks...)
	})
	if err != nil {
		return err
	}
	if tuned || q.Again || f.Lists == nil && len(q.Changes) > 0 {
		// Without new lists, the last ones stay.
		if err := o.make(ctx, q.Again); err != nil && q.Again {
			a.Trouble = err.Error()
		}
		changed = true
		if f, err = o.load(); err != nil {
			return err
		}
	}
	a.Shared, a.Made = f.State.Shared(), f.Made
	if !f.Made.Equal(q.Have) {
		a.Lists = f.Lists
	}
	for _, s := range []string{f.NoLists, f.NoHand} {
		if a.Trouble == "" {
			a.Trouble = s
		}
	}
	if err := json.NewEncoder(o.Out).Encode(a); err != nil {
		return err
	}
	if changed {
		_ = o.hand(ctx) // the next reply tells about it
	}
	return nil
}

func (o HubOptions) run(ctx context.Context) error {
	err := errors.Join(o.make(ctx, false), o.hand(ctx))
	f, failed := o.load()
	if failed != nil {
		return failed
	}
	if f.Lists != nil {
		fmt.Fprintf(o.Out, "Week of %s: %d tracks; %d wishes\n", f.Lists.Monday.Format("2 January"), len(f.Lists.Week), len(f.State.Shared().Reactions.Wishes))
	}
	return err
}

// stock is what the libraries have.
type stock struct {
	c          config.Config
	own, apart []shelved
	owned      suggest.Owned
}

type shelved struct {
	lib    music.Library
	albums []music.Album
}

// stock reads the libraries. All that count as owned have to answer.
func (o HubOptions) stock(ctx context.Context) (stock, error) {
	var s stock
	var err error
	if s.c, err = config.Load(o.ConfigPath); err != nil {
		return s, err
	}
	if len(s.c.Libraries) == 0 {
		return s, errors.New("the hub's config has no libraries")
	}
	own := mixed(s.c.Libraries)
	var all []music.Album
	for _, l := range s.c.Libraries {
		counts := slices.Contains(own, l)
		lib, err := open(l, o.CacheDir)
		x := shelved{lib: lib}
		if err == nil {
			err = lib.Albums(ctx, func(p []music.Album) { x.albums = slices.Clone(p) })
		}
		if err != nil {
			if counts {
				return s, fmt.Errorf("the hub can't read %s: %w", l.Name, err)
			}
			continue
		}
		if counts {
			s.own = append(s.own, x)
			all = append(all, x.albums...)
		} else {
			s.apart = append(s.apart, x)
		}
	}
	s.owned = suggest.NewOwned(all)
	return s, nil
}

// make makes the lists, and takes wishes off that have come true.
func (o HubOptions) make(ctx context.Context, again bool) error {
	return o.locked(ctx, "hub-work.lock", func() error {
		err := o.makeLists(ctx, again)
		_, failed := o.update(ctx, func(f *hubFile) {
			f.NoLists = ""
			if err != nil {
				f.NoLists = "the hub has no new lists: " + music.Printable(err.Error())
			}
		})
		return errors.Join(err, failed)
	})
}

func (o HubOptions) makeLists(ctx context.Context, again bool) error {
	f, err := o.load()
	if err != nil {
		return err
	}
	weeks := o.path("hub-weeks.json")
	if len(f.Weeks) > 0 {
		if err := addWeeks(weeks, f.Weeks); err != nil {
			return err
		}
		n := len(f.Weeks)
		if _, err := o.update(ctx, func(f *hubFile) { f.Weeks = f.Weeks[n:] }); err != nil {
			return err
		}
	}
	s, err := o.stock(ctx)
	if err != nil {
		return err
	}
	if s.c.ListenBrainz == "" {
		return errors.New("the hub's config needs your ListenBrainz user name, as listenbrainz: NAME")
	}
	shared := f.State.Shared()
	if shared.Suggestions != nil {
		s.c.Suggestions = *shared.Suggestions
	}
	q := ui.Question{Config: s.c, Whole: true, Reactions: shared.Reactions, Again: again}
	var libs []music.Library
	for _, x := range s.own {
		q.Albums = append(q.Albums, x.albums...)
		if sv, ok := x.lib.(suggest.Server); ok {
			q.Servers = append(q.Servers, sv)
		}
		libs = append(libs, x.lib)
	}
	made := o.Now()
	l, err := SuggestOptions{CacheDir: o.CacheDir, WeeksPath: weeks, ListenBrainz: o.ListenBrainz, Now: made, early: 4 * time.Hour}.lists(ctx, q)
	if err != nil {
		return err
	}
	if len(l.Week) == 0 && l.Note != "" {
		return errors.New(l.Note)
	}
	found, err := suggest.Look(ctx, l.Week, libs, len(libs))
	if err != nil {
		return err
	}
	there := map[string]bool{}
	for id := range found {
		there[id] = true
	}
	_, err = o.update(ctx, func(f *hubFile) {
		f.Lists, f.Made, f.There = &l, made, there
		f.State.Grant(s.owned.Has, o.Now())
	})
	return err
}

// addWeeks adds lists that a computer made, so that their songs don't come
// again. For a week with several, the first one counts.
func addWeeks(path string, more []week) error {
	ws, err := loadWeeks(path)
	if err != nil {
		return err
	}
	b, err := json.Marshal(append(ws, more...))
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

// hand hands the suggestions over, if there is a command for that.
func (o HubOptions) hand(ctx context.Context) error {
	return o.locked(ctx, "hub-work.lock", func() error {
		err := o.handNow(ctx)
		_, failed := o.update(ctx, func(f *hubFile) {
			f.NoHand = ""
			if err != nil {
				f.NoHand = "the hub couldn't hand the suggestions over: " + music.Printable(err.Error())
			}
		})
		return errors.Join(err, failed)
	})
}

func (o HubOptions) handNow(ctx context.Context) error {
	c, err := config.Load(o.ConfigPath)
	if err != nil || len(c.Suggestions.HandOver) == 0 {
		return err
	}
	f, err := o.load()
	if err != nil {
		return err
	}
	if f.Lists == nil && f.NoLists != "" {
		return nil // an empty list would look as if the user wanted nothing
	}
	s, err := o.stock(ctx)
	if err != nil {
		return err
	}
	day, week := monday(o.Now()), []suggest.Track(nil)
	if f.Lists != nil {
		day, week = f.Lists.Monday, f.Lists.Week
	}
	m := suggest.NewMessage(day, week, f.State.Shared().Reactions, s.owned, f.There)
	for _, x := range s.apart {
		ss, err := suggest.Tried(ctx, x.lib, x.albums, s.owned)
		if err != nil {
			return err
		}
		m.Owned = append(m.Owned, ss...)
	}
	return handOver(o.path("hub-handed.json"))(ctx, c.Suggestions.HandOver, m)
}
