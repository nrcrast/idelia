// Package app puts idelia's parts together, for the command and for tests.
package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/local"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui"
)

// Options configures New.
type Options struct {
	ConfigPath string
	CacheDir   string   // default: idelia in the user's cache folder
	MPV        string   // the mpv program; default "mpv"
	MPVArgs    []string // added to mpv's arguments, for tests
	Static     bool     // no blinking cursors, for tests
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
	p := player.New(player.Options{Source: from.source, Command: o.MPV, Args: o.MPVArgs})
	a, err := ui.New(ui.Options{
		Config: c,
		Static: o.Static,
		Player: p,
		Save:   func(c config.Config) error { return config.Save(o.ConfigPath, c) },
		Open: func(l config.Library) (music.Library, error) {
			var lib music.Library
			switch l.Type {
			case config.TypeFolder:
				lib = local.New(l.Name, l.Path, o.CacheDir)
			default:
				s, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
				if err != nil {
					return nil, err
				}
				lib = s
			}
			from.add(lib)
			return lib, nil
		},
	})
	return a, p.Close, err
}
