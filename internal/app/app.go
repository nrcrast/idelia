// Package app puts idelia's parts together, for the command and for tests.
package app

import (
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui"
)

// Options configures New.
type Options struct {
	ConfigPath string
	MPV        string   // the mpv program; default "mpv"
	MPVArgs    []string // added to mpv's arguments, for tests
	Static     bool     // no blinking cursors, for tests
}

// New returns the program's model, and a function that ends the music.
func New(o Options) (*ui.App, func(), error) {
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		return nil, nil, err
	}
	var p *player.Player
	end := func() {
		if p != nil {
			p.Close()
		}
	}
	a, err := ui.New(ui.Options{
		Config: c,
		Static: o.Static,
		Save:   func(c config.Config) error { return config.Save(o.ConfigPath, c) },
		Open: func(c config.Config) (music.Library, ui.Player, error) {
			l := c.Libraries[0]
			lib, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
			if err != nil {
				return nil, nil, err
			}
			p = player.New(player.Options{Source: lib.Source, Command: o.MPV, Args: o.MPVArgs})
			return lib, p, nil
		},
	})
	return a, end, err
}
