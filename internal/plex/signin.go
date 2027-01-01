package plex

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
)

const knock = 4 * time.Second // for a server at one of its addresses

// Place is where music is: a server, or one of its libraries.
type Place struct {
	Host    string `json:"host"` // the server's name
	ID      string `json:"id"`
	Address string `json:"address"`
	Folder  string `json:"folder,omitempty"` // empty for all music
}

func (p Place) String() string {
	if p.Folder == "" {
		return p.Host + " · all music"
	}
	return p.Host + " · " + p.Folder
}

// SignIn lets a new device into the user's Plex account, and makes a library of
// it. It is safe for concurrent use; the last Begin counts.
type SignIn struct {
	at  string // plex.tv; empty for the real one
	mu  sync.Mutex
	run *signing
}

type signing struct {
	account Account
	code    Code

	mu     sync.Mutex
	token  string
	hosts  []Host
	places []Place // that were found
}

// NewSignIn returns one that hasn't begun. at is plex.tv's address, for tests.
func NewSignIn(at string) *SignIn { return &SignIn{at: at} }

// Begin gets a code for a device that Plex doesn't know yet.
func (s *SignIn) Begin(ctx context.Context) (Code, error) {
	r := &signing{account: Account{Device: NewDevice(), At: s.at}}
	var err error
	if r.code, err = r.account.Begin(ctx); err != nil {
		return Code{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.run = r
	return r.code, nil
}

var errNotBegun = errors.New("signing in to Plex hasn't begun")

func (s *SignIn) now() (*signing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return nil, errNotBegun
	}
	return s.run, nil
}

// Look reports whether the user has typed the code, and then where there is
// music. Without any place, Plex knows no address at which a server answers.
func (s *SignIn) Look(ctx context.Context) (places []Place, typed bool, err error) {
	r, err := s.now()
	if err != nil {
		return nil, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token == "" {
		if r.token, err = r.account.Typed(ctx, r.code); err != nil || r.token == "" {
			return nil, false, err
		}
	}
	if r.hosts, err = r.account.Hosts(ctx, r.token); err != nil {
		return nil, true, err
	}
	if len(r.hosts) == 0 {
		return nil, true, errors.New("your Plex account has no server of your own")
	}
	r.places = nil
	for _, h := range r.hosts {
		at := reach(ctx, h)
		if at == "" {
			continue
		}
		ps, err := r.music(ctx, h, at)
		if err != nil && len(r.hosts) == 1 {
			return nil, true, err
		}
		r.places = append(r.places, ps...)
	}
	return slices.Clone(r.places), true, nil
}

// At looks for one of the user's servers at an address that they have typed.
func (s *SignIn) At(ctx context.Context, address string) ([]Place, error) {
	at, err := CleanAddress(address)
	if err != nil {
		return nil, err
	}
	r, err := s.now()
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.token == "" {
		return nil, errNotBegun
	}
	id, err := Is(ctx, at)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(r.hosts, func(h Host) bool { return h.ID == id })
	if i < 0 {
		return nil, errors.New("this Plex server isn't one of yours")
	}
	r.places, err = r.music(ctx, r.hosts[i], at)
	return slices.Clone(r.places), err
}

// Take returns the library for one of the places that were found.
func (s *SignIn) Take(_ context.Context, p Place) (config.Library, error) {
	r, err := s.now()
	if err != nil {
		return config.Library{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Contains(r.places, p) { // the access goes nowhere else
		return config.Library{}, errors.New("this isn't one of your Plex libraries")
	}
	name := p.Folder
	if name == "" {
		name = p.Host
	}
	d := r.account.Device
	return config.Library{Name: name, Type: config.TypePlex, URL: p.Address, Folder: p.Folder, Host: p.ID, Device: d.ID, Key: d.Key}, nil
}

// reach returns the best address at which a server answers, or "".
func reach(ctx context.Context, h Host) string {
	ctx, cancel := context.WithTimeout(ctx, knock)
	defer cancel()
	as := make([]chan bool, len(h.Addresses))
	for i, at := range h.Addresses {
		as[i] = make(chan bool, 1)
		go func() { id, err := Is(ctx, at); as[i] <- err == nil && id == h.ID }()
	}
	for i := range as {
		if <-as[i] {
			return h.Addresses[i]
		}
	}
	return ""
}

// music returns a server's libraries with music, and before them all together
// if there are several.
func (r *signing) music(ctx context.Context, h Host, at string) ([]Place, error) {
	x := NewAccess(r.account, h.ID, "")
	x.Start(h.Token)
	c, err := New(h.Name, at, x)
	if err != nil {
		return nil, err
	}
	names, err := c.Folders(ctx)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("your Plex server has no library with music")
	}
	out := []Place{{Host: h.Name, ID: h.ID, Address: at}}
	if len(names) > 1 {
		for _, n := range names {
			out = append(out, Place{h.Name, h.ID, at, n})
		}
	}
	return out, nil
}
