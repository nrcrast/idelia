// Package app puts idelia's parts together, for the command and for tests.
package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/hub"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/local"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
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
	MPV          string        // the mpv program; default "mpv"
	MPVArgs      []string      // added to mpv's arguments, for tests
	CheckEvery   time.Duration // how often servers are asked for changes
	Static       bool          // no blinking cursors, for tests
	// Covers is the way to draw them here, whatever the settings say; from
	// $IDELIA_COVERS.
	Covers string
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
func (s *sources) onServer(ctx context.Context, t music.Track) (sv server, id string, err error) {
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

type server interface {
	music.Library
	Playing(ctx context.Context, trackID string) error
	Played(ctx context.Context, trackID string, at time.Time) error
	LastPlayed(ctx context.Context, trackID string) (time.Time, error)
}

// server returns the library with that name if it is a server, or nil.
func (s *sources) server(name string) server {
	s.mu.Lock()
	defer s.mu.Unlock()
	sv, _ := s.libs[name].(server)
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
	from := &sources{libs: map[string]music.Library{}}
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
	stations, saveStations := loadStations(o.StationsPath)
	if o.ReactionsPath == "" {
		o.ReactionsPath = filepath.Join(filepath.Dir(o.QueuePath), "reactions.json")
	}
	reactions, saveReactions := loadReactions(o.ReactionsPath)
	var with *member
	if len(c.Hub) > 0 {
		keepReactions, keepStations := saveReactions, saveStations // both are others below
		weeks, _ := loadWeeks(filepath.Join(filepath.Dir(o.QueuePath), "weeks.json"))
		with = join(c.Hub, filepath.Join(filepath.Dir(o.QueuePath), "shared.json"),
			hub.Shared{Reactions: reactions, Stations: stations, Suggestions: &c.Suggestions}, weeks,
			func(x hub.Shared) { _, _ = keepReactions(x.Reactions), keepStations(x.Stations) })
		reactions, stations = with.shared().Reactions, with.shared().Stations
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
	var discover func(context.Context, ui.Question) (suggest.Lists, error)
	if o.ListenBrainz != nil {
		discover = SuggestOptions{CacheDir: o.CacheDir, WeeksPath: filepath.Join(filepath.Dir(o.QueuePath), "weeks.json"), ListenBrainz: o.ListenBrainz}.lists
	}
	save := func(c config.Config) error { return config.Save(o.ConfigPath, c) }
	hand := handOver(filepath.Join(filepath.Dir(o.QueuePath), "handed.json"))
	var shared *ui.Hub
	if with != nil {
		// The hub makes the lists and hands them over.
		discover, hand = with.lists, nil
		shared = &ui.Hub{Sync: with.sync, Shared: with.shared}
		saveReactions = func(r suggest.Reactions) error { return with.change(func(x *hub.Shared) { x.Reactions = r }) }
		saveStations = func(ss []music.Station) error { return with.change(func(x *hub.Shared) { x.Stations = ss }) }
		alone := save
		save = func(c config.Config) error {
			if err := alone(c); err != nil {
				return err
			}
			return with.change(func(x *hub.Shared) { x.Suggestions = &c.Suggestions })
		}
	}
	if o.Terminal == nil {
		o.Terminal = os.Stdout
	}
	here, _ := cover.Parse(o.Covers)
	a, err := ui.New(ui.Options{
		Cover:         covers{filepath.Join(o.CacheDir, "covers"), from}.get,
		Lyrics:        from.lyrics,
		CoversHere:    here,
		CoversBest:    cover.Best(os.Getenv, o.Look.Colours),
		Terminal:      o.Terminal,
		Look:          o.Look,
		Hub:           shared,
		Discover:      discover,
		Reactions:     reactions,
		SaveReactions: saveReactions,
		OpenLink:      o.OpenLink,
		HandOver:      hand,
		Similar:       similar,
		Stations:      stations,
		SaveStations:  saveStations,
		Config:        c,
		Static:        o.Static,
		CheckEvery:    o.CheckEvery,
		Player:        p,
		Keep:          keep,
		Save:          save,
		Open: func(l config.Library) (music.Library, error) {
			lib, err := open(l, o.CacheDir)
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
		p.Close()
		stop()
		_ = keep()
	}
	return a, end, nil
}
