package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

// keeper does a server's work: it keeps what is shared in files, and makes
// the lists.
type keeper struct {
	config       string // the file with the libraries
	dir, cache   string
	listenBrainz *listenbrainz.Client
	now          func() time.Time
	plex         *plexing
}

// sharedFile is all that the server keeps, besides the lists of earlier weeks.
type sharedFile struct {
	Version int
	State   share.State
	Weeks   []week `json:",omitempty"` // of joined computers, until the next lists
	Made    time.Time
	Lists   *suggest.Lists  `json:",omitempty"`
	There   map[string]bool `json:",omitempty"` // IDs of the week's tracks that are owned
	NoLists string          `json:",omitempty"` // why the last ones couldn't be made
	NoHand  string          `json:",omitempty"` // and handed over
	// Wanted is what plugins get, and Fetched what each of them said last.
	Wanted  *suggest.Message             `json:",omitempty"`
	Fetched map[string][]suggest.Fetched `json:",omitempty"`
}

func (k keeper) path(name string) string { return filepath.Join(k.dir, name) }

// locked runs f while no other process does so with the same name. The system
// lets go of the lock if this one dies.
func (k keeper) locked(ctx context.Context, name string, f func() error) error {
	if err := os.MkdirAll(k.dir, 0o700); err != nil {
		return err
	}
	l, err := os.OpenFile(k.path(name), os.O_CREATE|os.O_RDWR, 0o600)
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
			return errors.New("the idelia server is busy")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (k keeper) load() (sharedFile, error) {
	f := sharedFile{Version: share.Version, State: share.State{}}
	b, err := os.ReadFile(k.path("shared.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		return f, fmt.Errorf("what the idelia server keeps can't be read: %w", err)
	}
	if f.Version > share.Version {
		return f, errors.New("what the idelia server keeps is from a newer version; update it")
	}
	if f.State == nil {
		f.State = share.State{}
	}
	return f, nil
}

// update changes what the server keeps. Nobody else does at the same time.
func (k keeper) update(ctx context.Context, change func(*sharedFile)) (f sharedFile, err error) {
	err = k.locked(ctx, "shared.lock", func() error {
		if f, err = k.load(); err != nil {
			return err
		}
		change(&f)
		f.State.Prune(k.now())
		b, err := json.Marshal(f)
		if err != nil {
			return err
		}
		return writeFile(k.path("shared.json"), b)
	})
	return f, err
}

var errNoMessage = errors.New("this isn't a message from idelia")

// take adds a device's changes, and tells what has to be done then.
func (k keeper) take(ctx context.Context, q share.Request) (a share.Reply, f sharedFile, due server.Job, err error) {
	if q.Version < 1 {
		return a, f, due, errNoMessage
	}
	if q.Version > share.Version {
		return a, f, due, errors.New("idelia here is newer than the idelia server; update the idelia server")
	}
	a = share.Reply{Version: share.Version, Done: []string{}}
	changed, tuned := false, false
	f, err = k.update(ctx, func(f *sharedFile) {
		for _, c := range q.Changes {
			known, did := f.State.Apply(c, k.now())
			if !known {
				a.Unknown = append(a.Unknown, c.ID)
				continue
			}
			a.Done = append(a.Done, c.ID)
			changed = changed || did
			tuned = tuned || did && c.Do == share.Setting
		}
		f.Weeks = append(f.Weeks, q.Weeks...)
	})
	due.Lists = tuned || q.Again || f.Lists == nil && len(q.Changes) > 0
	due.Again, due.Hand = q.Again, changed || due.Lists
	return a, f, due, err
}

// answer adds what is shared, and the lists if the device has others.
func (f sharedFile) answer(a share.Reply, q share.Request) share.Reply {
	a.Shared, a.Made = f.State.Shared(), f.Made
	var week []suggest.Track
	if f.Lists != nil {
		week = f.Lists.Week
	}
	a.Fetched = suggest.Furthest(f.Fetched, week, a.Shared.Reactions.Wishes)
	if !f.Made.Equal(q.Have) {
		a.Lists = f.Lists
	}
	for _, s := range []string{f.NoLists, f.NoHand} {
		if a.Trouble == "" {
			a.Trouble = s
		}
	}
	return a
}

// Do makes the lists and hands over, and says what there is then.
func (k keeper) Do(ctx context.Context, j server.Job) (string, error) {
	var err error
	if j.Lists {
		err = k.make(ctx, j.Again)
	}
	if j.Hand {
		err = errors.Join(err, k.hand(ctx, j.Fetch))
	}
	f, failed := k.load()
	if failed != nil {
		return "", failed
	}
	if f.Lists == nil || !j.Lists {
		return "", err
	}
	return fmt.Sprintf("Week of %s: %d tracks; %d wishes", f.Lists.Monday.Format("2 January"), len(f.Lists.Week), len(f.State.Shared().Reactions.Wishes)), err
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
func (k keeper) stock(ctx context.Context) (stock, error) {
	var s stock
	var err error
	if s.c, err = config.Load(k.config); err != nil {
		return s, err
	}
	if len(s.c.Libraries) == 0 {
		return s, errors.New("it has no libraries yet")
	}
	own := mixed(s.c.Libraries)
	var all []music.Album
	for _, l := range s.c.Libraries {
		counts := slices.Contains(own, l)
		lib, err := k.open(l)
		x := shelved{lib: lib}
		if err == nil {
			err = lib.Albums(ctx, func(p []music.Album) { x.albums = slices.Clone(p) })
		}
		if err != nil {
			if counts {
				return s, fmt.Errorf("it can't read %s: %w", l.Name, err)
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
func (k keeper) make(ctx context.Context, again bool) error {
	return k.locked(ctx, "work.lock", func() error {
		err := k.makeLists(ctx, again)
		_, failed := k.update(ctx, func(f *sharedFile) {
			f.NoLists = ""
			if err != nil {
				err = errors.New("the idelia server has no new lists: " + music.Printable(err.Error()))
				f.NoLists = err.Error()
			}
		})
		return errors.Join(err, failed)
	})
}

func (k keeper) makeLists(ctx context.Context, again bool) error {
	f, err := k.load()
	if err != nil {
		return err
	}
	weeks := k.path("weeks.json")
	if len(f.Weeks) > 0 {
		if err := addWeeks(weeks, f.Weeks); err != nil {
			return err
		}
		n := len(f.Weeks)
		if _, err := k.update(ctx, func(f *sharedFile) { f.Weeks = f.Weeks[n:] }); err != nil {
			return err
		}
	}
	s, err := k.stock(ctx)
	if err != nil {
		return err
	}
	if s.c.ListenBrainz == "" {
		return errors.New("it needs your ListenBrainz user name")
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
	made := k.now()
	l, err := SuggestOptions{CacheDir: k.cache, WeeksPath: weeks, ListenBrainz: k.listenBrainz, Now: made, early: 4 * time.Hour}.lists(ctx, q)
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
	_, err = k.update(ctx, func(f *sharedFile) {
		f.Lists, f.Made, f.There = &l, made, there
		f.State.Grant(s.owned.Has, k.now())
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

// hand hands the suggestions over, if there is a command for that, and keeps
// them for plugins if there are any.
func (k keeper) hand(ctx context.Context, fetch bool) error {
	return k.locked(ctx, "work.lock", func() error {
		err := k.handNow(ctx, fetch)
		_, failed := k.update(ctx, func(f *sharedFile) {
			f.NoHand = ""
			if err != nil {
				err = errors.New("the idelia server couldn't hand the suggestions over: " + music.Printable(err.Error()))
				f.NoHand = err.Error()
			}
		})
		return errors.Join(err, failed)
	})
}

func (k keeper) handNow(ctx context.Context, fetch bool) error {
	c, err := config.Load(k.config)
	if err != nil || len(c.Suggestions.HandOver) == 0 && !fetch {
		return err
	}
	f, err := k.load()
	if err != nil {
		return err
	}
	if f.Lists == nil && f.NoLists != "" {
		return nil // an empty list would look as if the user wanted nothing
	}
	s, err := k.stock(ctx)
	if err != nil {
		return err
	}
	day, week := monday(k.now()), []suggest.Track(nil)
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
	if fetch {
		if _, err := k.update(ctx, func(f *sharedFile) { f.Wanted = &m }); err != nil {
			return err
		}
	}
	if len(c.Suggestions.HandOver) == 0 {
		return nil
	}
	return handOver(k.path("handed.json"))(ctx, c.Suggestions.HandOver, m)
}

// Wanted returns what plugins get.
func (k keeper) Wanted() (w api.Wanted, err error) {
	f, err := k.load()
	if err != nil || f.Wanted == nil {
		return w, err
	}
	b, err := json.Marshal(f.Wanted)
	if err != nil {
		return w, err
	}
	sum := sha256.Sum256(b)
	return api.Wanted{Tag: hex.EncodeToString(sum[:8]), Message: *f.Wanted}, nil
}

// Fetched keeps what a plugin reports.
func (k keeper) Fetched(ctx context.Context, plugin string, items []suggest.Fetched) error {
	f, err := k.load()
	if err != nil || slices.Equal(f.Fetched[plugin], items) {
		return err // it says the same most of the time
	}
	_, err = k.update(ctx, func(f *sharedFile) {
		if len(items) == 0 {
			delete(f.Fetched, plugin)
			return
		}
		if f.Fetched == nil {
			f.Fetched = map[string][]suggest.Fetched{}
		}
		f.Fetched[plugin] = items
	})
	return err
}
