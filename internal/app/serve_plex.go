package app

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/server/api"
)

// plexing is how the server gets into Plex. One device at a time can let it in.
type plexing struct {
	at   string   // plex.tv; empty for the real one
	from *sources // has the access

	mu sync.Mutex
	by string // the device that began
	in *plex.SignIn
}

func newPlexing(at string) *plexing {
	return &plexing{at: at, from: &sources{libs: map[string]music.Library{}, plex: map[string]*plex.Access{}}}
}

// open returns any library of the server's.
func (k keeper) open(l config.Library) (music.Library, error) {
	if l.Type == config.TypePlex {
		return k.plex.from.openPlex(l, k.plex.at, k.cache)
	}
	return open(l, k.cache)
}

func (k keeper) Open(l config.Library) (server.Whole, error) {
	x, err := k.open(l)
	if err != nil {
		return nil, err
	}
	w, ok := x.(server.Whole)
	if !ok {
		return nil, errors.New("pages can't use this library")
	}
	return w, nil
}

// Entry says that a login works, unless there is only Plex. Without a library,
// signing in says what to do.
func (k keeper) Entry() api.Entry {
	c, err := config.Load(k.config)
	has := func(kind string) bool {
		return slices.ContainsFunc(c.Libraries, func(l config.Library) bool { return l.Type == kind })
	}
	return api.Entry{Login: err != nil || has(config.TypeSubsonic) || !has(config.TypePlex)}
}

func (k keeper) PlexBegin(ctx context.Context, by string) (api.PlexCode, error) {
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	in := plex.NewSignIn(k.plex.at)
	c, err := in.Begin(ctx)
	if err != nil {
		return api.PlexCode{}, err
	}
	k.plex.mu.Lock()
	defer k.plex.mu.Unlock()
	k.plex.by, k.plex.in = by, in
	return api.PlexCode{Code: c.Text, Until: c.Until}, nil
}

// signing returns what a device has begun. Nobody else can go on with it.
func (p *plexing) signing(by string) (*plex.SignIn, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.in == nil || p.by != by {
		return nil, errors.New("another device signs in to Plex, or none does. Get a new code")
	}
	return p.in, nil
}

func (k keeper) PlexLook(ctx context.Context, by string) (x api.PlexFound, err error) {
	in, err := k.plex.signing(by)
	if err != nil {
		return api.PlexFound{Error: err.Error()}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	if x.Places, x.Typed, err = in.Look(ctx); err != nil && (x.Typed || errors.Is(err, plex.ErrRefused)) {
		x.Error, err = err.Error(), nil
	}
	return x, err
}

func (k keeper) PlexAt(ctx context.Context, by, address string) (x api.PlexFound, err error) {
	in, err := k.plex.signing(by)
	if err != nil {
		return x, err
	}
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	x.Typed = true
	x.Places, err = in.At(ctx, address)
	return x, err
}

// PlexTake adds a library, or takes the place of the one with the same music.
func (k keeper) PlexTake(ctx context.Context, by string, p plex.Place) (api.Library, error) {
	in, err := k.plex.signing(by)
	if err != nil {
		return api.Library{}, err
	}
	l, err := in.Take(ctx, p)
	if err != nil {
		return api.Library{}, err
	}
	var old *config.Library
	if err := k.change(ctx, func(c *config.Config) error {
		i := slices.IndexFunc(c.Libraries, func(x config.Library) bool {
			return x.Type == config.TypePlex && x.Host == l.Host && x.Folder == l.Folder
		})
		if i < 0 {
			l.Name = c.FreeName(l.Name)
			c.Libraries = append(c.Libraries, l)
			return nil
		}
		was := c.Libraries[i]
		l.Name, l.Apart, old = was.Name, was.Apart, &was
		c.Libraries[i] = l
		return nil
	}); err != nil {
		return api.Library{}, err
	}
	if old != nil {
		k.plex.from.forget(*old, k.cache)
	}
	k.plex.mu.Lock()
	if k.plex.in == in {
		k.plex.by, k.plex.in = "", nil
	}
	k.plex.mu.Unlock()
	return public(l), nil
}

// public is what devices get to know about a library.
func public(l config.Library) api.Library {
	x := api.Of(l)
	x.User, x.Salt, x.Token = "", "", ""
	if l.Type == config.TypePlex {
		x.Kind = api.KindPlex
	}
	return x
}
