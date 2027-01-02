// Package app puts idelia's parts together, for the command and for tests.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/local"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// Options configures New.
type Options struct {
	ConfigPath    string
	CacheDir      string             // default: idelia in the user's cache folder
	QueuePath     string             // default: idelia/queue.json in the user's state folder
	PlaysPath     string             // default: plays.json beside the queue
	ReactionsPath string             // default: reactions.json beside the queue
	OpenLink      func(string) error // default: the user's browser
	StationsPath  string             // default: stations.json beside the queue
	// ListenBrainz knows similar artists, for the radio; nil for none.
	ListenBrainz *listenbrainz.Client
	MPV          string           // the mpv program; default "mpv"
	MPVArgs      []string         // added to mpv's arguments, for tests
	CheckEvery   time.Duration    // how often servers are asked for changes
	Static       bool             // no blinking cursors, for tests
	Now          func() time.Time // for what depends on the day; default time.Now
	// Covers is the way to draw them here, whatever the settings say; from
	// $IDELIA_COVERS.
	Covers string
	// PlexAt is the address of plex.tv; for tests.
	PlexAt string
	// Look is what the colours depend on: the terminal's background, and how
	// many colours it has.
	Look theme.Terminal
	// Terminal gets the pictures; default the standard output.
	Terminal io.Writer
}

// sources finds the library of a track, for the player. A library stays
// known after its removal, for what is still in the queue.
type sources struct {
	mu   sync.Mutex
	libs map[string]music.Library
	// plex has the access of each device to each server, so that two libraries
	// with the same one don't renew it twice.
	plex map[string]*plex.Access
}

func (s *sources) add(l music.Library) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.libs[l.Name()] = l
}

func (s *sources) source(t music.Track) (string, error) {
	s.mu.Lock()
	l := s.libs[t.Library]
	s.mu.Unlock()
	if l == nil {
		return "", errors.New("its library is gone")
	}
	return l.Source(t)
}

// lyrics returns the words of a track, or nil if its library has none.
func (s *sources) lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error) {
	s.mu.Lock()
	l := s.libs[t.Library]
	s.mu.Unlock()
	if x, ok := l.(interface {
		Lyrics(context.Context, music.Track) (*lyrics.Lyrics, error)
	}); ok {
		return x.Lyrics(ctx, t)
	}
	return nil, nil
}

// check returns why the library of a track can't be used, or nil.
func (s *sources) check(t music.Track) error {
	s.mu.Lock()
	l := s.libs[t.Library]
	s.mu.Unlock()
	if l == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return l.Check(ctx)
}

// onServer finds the track that a play counts for: itself, or the same one on
// a server if t is from a local copy of an album. Without one, server is nil.
func (s *sources) onServer(ctx context.Context, t music.Track) (sv listener, id string, err error) {
	if sv := s.server(t.Library); sv != nil {
		return sv, t.ID, nil
	}
	var failed error
	for _, c := range t.Twins {
		sv := s.server(c.Library)
		if sv == nil {
			continue
		}
		ts, err := sv.Tracks(ctx, c.ID)
		if err != nil {
			failed = err
			continue
		}
		if i := music.SameTrack(t, ts); i >= 0 {
			return sv, ts[i].ID, nil // once is enough
		}
	}
	return nil, "", failed
}

type listener interface {
	music.Library
	Playing(ctx context.Context, trackID string) error
	Played(ctx context.Context, trackID string, at time.Time) error
	LastPlayed(ctx context.Context, trackID string) (time.Time, error)
}

// server returns the library with that name if it is a server, or nil.
func (s *sources) server(name string) listener {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv, _ := s.libs[name].(listener)
	return sv
}

func open(l config.Library, cacheDir string) (music.Library, error) {
	if l.Type == config.TypeFolder {
		return local.New(l.Name, l.Path, cacheDir), nil
	}
	c, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
	if err != nil {
		return nil, err
	}
	return c.In(l.Folder), nil
}

// access returns what opens the server of a Plex library. s.mu is held.
func (s *sources) access(l config.Library, at, cacheDir string) *plex.Access {
	id := l.Device + " " + l.Host
	x := s.plex[id]
	if x == nil {
		a := plex.Account{Device: plex.Device{ID: l.Device, Key: l.Key}, At: at}
		sum := sha256.Sum256([]byte(id)) // the config could have anything
		x = plex.NewAccess(a, l.Host, filepath.Join(cacheDir, "plex", hex.EncodeToString(sum[:8])+".json"))
		s.plex[id] = x
	}
	return x
}

// forget deletes the access of a library that isn't used any more.
func (s *sources) forget(l config.Library, cacheDir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.access(l, "", cacheDir).Forget()
	delete(s.plex, l.Device+" "+l.Host)
}

// openPlex returns a library on a Plex server.
func (s *sources) openPlex(l config.Library, at, cacheDir string) (music.Library, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := plex.New(l.Name, l.URL, s.access(l, at, cacheDir))
	if err != nil {
		return nil, err
	}
	return c.In(l.Folder), nil
}

// New returns the program's model, and a function that ends the music.
func New(o Options) (*ui.App, func(), error) {
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		return nil, nil, err
	}
	if o.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return nil, nil, err
		}
		o.CacheDir = filepath.Join(dir, "idelia")
	}
	from := &sources{libs: map[string]music.Library{}, plex: map[string]*plex.Access{}}
	if o.QueuePath == "" {
		if o.QueuePath, err = queuePath(); err != nil {
			return nil, nil, err
		}
	}
	if o.PlaysPath == "" {
		o.PlaysPath = filepath.Join(filepath.Dir(o.QueuePath), "plays.json")
	}
	if o.StationsPath == "" {
		o.StationsPath = filepath.Join(filepath.Dir(o.QueuePath), "stations.json")
	}
	if o.ReactionsPath == "" {
		o.ReactionsPath = filepath.Join(filepath.Dir(o.QueuePath), "reactions.json")
	}
	j := &joined{}
	shared, err := o.sharing(c, j)
	if err != nil {
		return nil, nil, err
	}
	if o.OpenLink == nil {
		o.OpenLink = openLink
	}
	pl := newPlays(o.PlaysPath, from)
	p := player.New(player.Options{Source: from.source, Check: from.check, Report: pl.report, Command: o.MPV, Args: o.MPVArgs}, loadQueue(o.QueuePath))
	keep := func() error { return saveQueue(o.QueuePath, p.Saved()) }
	var similar func(context.Context, string) ([]string, error)
	if o.ListenBrainz != nil {
		similar = func(ctx context.Context, mbid string) ([]string, error) {
			return suggest.Similar(ctx, o.ListenBrainz, mbid)
		}
	}
	if o.Terminal == nil {
		o.Terminal = os.Stdout
	}
	here, _ := cover.Parse(o.Covers)
	a, err := ui.New(ui.Options{
		Cover:      covers{filepath.Join(o.CacheDir, "covers"), from}.get,
		Lyrics:     from.lyrics,
		CoversHere: here,
		CoversBest: cover.Best(os.Getenv, o.Look.Colours),
		Terminal:   o.Terminal,
		Look:       o.Look,
		OpenLink:   o.OpenLink,
		Similar:    similar,
		Config:     c,
		Static:     o.Static,
		Now:        o.Now,
		CheckEvery: o.CheckEvery,
		Plex:       func() ui.PlexSignIn { return plex.NewSignIn(o.PlexAt) },
		Player:     p,
		Keep:       keep,
		Sharing:    shared,
		Share:      func(c config.Config) (ui.Sharing, error) { return o.sharing(c, j) },
		Pair:       pair,
		Open: func(l config.Library) (music.Library, error) {
			lib, err := open(l, o.CacheDir)
			if l.Type == config.TypePlex {
				lib, err = from.openPlex(l, o.PlexAt, o.CacheDir)
			}
			if err != nil {
				return nil, err
			}
			from.add(lib)
			return lib, nil
		},
	})
	if err != nil {
		p.Close()
		return nil, nil, err
	}
	stop := pl.start()
	end := func() {
		j.leave()
		p.Close()
		stop()
		_ = keep()
	}
	return a, end, nil
}
