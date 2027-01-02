// Package server lets the user's devices share what idelia keeps, over HTTP.
// It knows who has access and when work is due; the work itself is a Keeper's.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
)

const (
	mostSync  = 16 << 20
	mostOther = 64 << 10
	mostNews  = 2 << 20
	jobLimit  = 10 * time.Minute
	stopLimit = 5 * time.Second
)

// Job is work that takes long, so that no device waits for it.
type Job struct {
	Lists bool // make them if they are due
	Again bool // even if they aren't
	Hand  bool // hand the suggestions over
	Fetch bool // and work out what is wanted, as a plugin asks for it
}

func (j Job) with(k Job) Job {
	return Job{j.Lists || k.Lists, j.Again || k.Again, j.Hand || k.Hand, j.Fetch || k.Fetch}
}

// Keeper keeps what is shared.
type Keeper interface {
	// Sync adds changes and answers. The Job is what has to be done then.
	Sync(context.Context, share.Request) (share.Reply, Job, error)
	// Do does it, and says in a line what came out.
	Do(context.Context, Job) (string, error)
	Setup() (api.Setup, error)
	SetLibrary(context.Context, api.Library) error
	SetUser(context.Context, string) error
	// Similar returns the names of artists similar to one, by its MusicBrainz ID.
	Similar(ctx context.Context, mbid string) ([]string, error)
	// Library returns a library with its login, by its name.
	Library(name string) (config.Library, error)
	// Open returns one that the server answers for itself, as its server
	// doesn't speak what pages do.
	Open(config.Library) (Whole, error)
	// Entry says how to sign in.
	Entry() api.Entry
	// PlexBegin and the others let the server into Plex. by is the device that
	// asks.
	PlexBegin(ctx context.Context, by string) (api.PlexCode, error)
	PlexLook(ctx context.Context, by string) (api.PlexFound, error)
	PlexAt(ctx context.Context, by, address string) (api.PlexFound, error)
	PlexTake(ctx context.Context, by string, p plex.Place) (api.Library, error)
	// SignIn checks a login with the music server. It returns
	// subsonic.ErrRefused if it is wrong or not that of the server's user.
	SignIn(context.Context, api.Login) error
	// Wanted returns what is to be fetched. Its tag is empty as long as that
	// isn't known.
	Wanted() (api.Wanted, error)
	// Fetched keeps what a plugin reports, in place of what it did before.
	Fetched(ctx context.Context, plugin string, items []suggest.Fetched) error
}

// Options configures New.
type Options struct {
	Dir    string // where the data is
	Keeper Keeper
	Log    io.Writer
	Every  time.Duration    // how often lists may be due; default an hour
	Now    func() time.Time // default time.Now
	Web    string           // the folder with the web player; empty for none
	Limit  time.Duration    // for an answer that isn't a file; default two minutes
}

// Server is one.
type Server struct {
	o    Options
	devs *devices
	log  *log.Logger

	mu    sync.Mutex
	due   Job
	doing Job
	wake  chan struct{}
	news  chan struct{}     // closed when something may have changed for plugins
	quit  chan struct{}     // closed when the server stops
	wrong []time.Time       // logins, and those being tried
	own   map[string]*owned // libraries that the server answers for
}

// New returns a server with the data in a folder, which may be empty.
func New(o Options) (*Server, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Every == 0 {
		o.Every = time.Hour
	}
	if o.Limit == 0 {
		o.Limit = 2 * time.Minute
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	d, err := loadDevices(o.Dir, o.Now)
	if err != nil {
		return nil, err
	}
	return &Server{o: o, devs: d, log: log.New(o.Log, "", log.LstdFlags), wake: make(chan struct{}, 1),
		news: make(chan struct{}), quit: make(chan struct{})}, nil
}

// Run answers on l and makes lists when they are due, until ctx ends.
func (s *Server) Run(ctx context.Context, l net.Listener) error {
	h := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: s.o.Limit / 2,
		WriteTimeout: s.o.Limit, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	s.log.Printf("idelia server on %s", l.Addr())
	if len(s.devs.list("")) == 0 {
		s.log.Print("no device is paired yet; idelia pair shows a code for one")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	worked := make(chan struct{})
	go func() { defer close(worked); s.Work(ctx) }()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		close(s.quit) // nobody has to wait for news any more
		end, cancel := context.WithTimeout(context.Background(), stopLimit)
		defer cancel()
		if h.Shutdown(end) != nil {
			h.Close()
		}
	}()
	err := h.Serve(l)
	cancel()
	<-stopped
	<-worked
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Work does what is due, until ctx ends.
func (s *Server) Work(ctx context.Context) {
	t := time.NewTicker(s.o.Every)
	defer t.Stop()
	s.add(Job{Lists: true, Hand: true})
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.add(Job{Lists: true, Hand: true})
			continue
		case <-s.wake:
		}
		s.mu.Lock()
		j := s.due
		s.due, s.doing = Job{}, j
		s.mu.Unlock()
		if j == (Job{}) {
			continue
		}
		j.Fetch = j.Hand && s.devs.anyCan(api.MayWanted)
		limited, cancel := context.WithTimeout(ctx, jobLimit)
		said, err := s.o.Keeper.Do(limited, j)
		cancel()
		s.mu.Lock()
		s.doing = Job{}
		s.mu.Unlock()
		s.tell()
		if said != "" {
			s.log.Print(said)
		}
		if err != nil && ctx.Err() == nil {
			s.log.Print(music.Printable(err.Error()))
		}
	}
}

func (s *Server) add(j Job) {
	if j == (Job{}) {
		return
	}
	s.mu.Lock()
	s.due = s.due.with(j)
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default: // it will look anyway
	}
}

// making reports whether there may soon be new lists.
func (s *Server) making() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.due.Lists || s.doing.Lists
}

// Handler answers requests.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { answer(w, struct{}{}, nil) })
	m.HandleFunc("POST /api/pair", s.pair)
	m.HandleFunc("POST /api/signin", s.signIn)
	m.HandleFunc("GET /api/signin", func(w http.ResponseWriter, _ *http.Request) { answer(w, s.o.Keeper.Entry(), nil) })
	// with is for a call that needs a permission, or a device if that is empty.
	with := func(pattern, may string, f func(http.ResponseWriter, *http.Request, device)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			d, err := s.devs.who(key)
			if !ok || err != nil {
				fail(w, http.StatusUnauthorized, errUnpair)
				return
			}
			if may == "" && d.Plugin || may != "" && !d.can(may) {
				fail(w, http.StatusForbidden, errors.New("this key isn't for that"))
				return
			}
			f(w, r, d)
		})
	}
	known := func(pattern string, f func(http.ResponseWriter, *http.Request, device)) { with(pattern, "", f) }
	with("GET /api/wanted", api.MayWanted, s.wanted)
	with("PUT /api/fetched", api.MayWanted, s.fetched)
	known("POST /api/sync", s.sync)
	known("POST /api/code", func(w http.ResponseWriter, r *http.Request, _ device) {
		var x api.For
		if r.ContentLength != 0 && !read(w, r, mostOther, &x) {
			return
		}
		c, err := NewCode(s.o.Dir, s.o.Now(), x.Plugin)
		answer(w, c, err)
	})
	known("GET /api/devices", func(w http.ResponseWriter, _ *http.Request, d device) { answer(w, s.devs.list(d.ID), nil) })
	known("DELETE /api/devices/{id}", func(w http.ResponseWriter, r *http.Request, d device) {
		id := r.PathValue("id")
		if id == "self" {
			id = d.ID
		}
		name, err := s.devs.remove(id)
		if err == nil {
			s.log.Printf("%q has no access any more", name)
			s.tell()
			err = s.o.Keeper.Fetched(r.Context(), id, nil)
		}
		answer(w, nil, err)
	})
	known("GET /api/setup", func(w http.ResponseWriter, _ *http.Request, _ device) {
		x, err := s.o.Keeper.Setup()
		answer(w, x, err)
	})
	known("GET /api/similar/{artist}", func(w http.ResponseWriter, r *http.Request, _ device) {
		names, err := s.o.Keeper.Similar(r.Context(), r.PathValue("artist"))
		if names == nil {
			names = []string{}
		}
		answer(w, names, err)
	})
	known("PUT /api/setup/library", func(w http.ResponseWriter, r *http.Request, _ device) {
		var l api.Library
		if read(w, r, mostOther, &l) {
			s.changed(w, s.o.Keeper.SetLibrary(r.Context(), l))
		}
	})
	known("POST /api/setup/plex", func(w http.ResponseWriter, r *http.Request, d device) {
		x, err := s.o.Keeper.PlexBegin(r.Context(), d.ID)
		answer(w, x, err)
	})
	known("GET /api/setup/plex", func(w http.ResponseWriter, r *http.Request, d device) {
		x, err := s.o.Keeper.PlexLook(r.Context(), d.ID)
		answer(w, x, err)
	})
	known("PUT /api/setup/plex", func(w http.ResponseWriter, r *http.Request, d device) {
		var at api.PlexAddress
		if read(w, r, mostOther, &at) {
			x, err := s.o.Keeper.PlexAt(r.Context(), d.ID, at.Address)
			answer(w, x, err)
		}
	})
	known("POST /api/setup/plex/library", func(w http.ResponseWriter, r *http.Request, d device) {
		var p plex.Place
		if read(w, r, mostOther, &p) {
			l, err := s.o.Keeper.PlexTake(r.Context(), d.ID, p)
			if err == nil {
				s.log.Print("the idelia server plays from Plex")
				s.add(Job{Lists: true, Hand: true})
			}
			answer(w, l, err)
		}
	})
	known("PUT /api/setup/listenbrainz", func(w http.ResponseWriter, r *http.Request, _ device) {
		var name string
		if read(w, r, mostOther, &name) {
			s.changed(w, s.o.Keeper.SetUser(r.Context(), name))
		}
	})
	m.HandleFunc("GET /rest/{call}", s.music)
	m.HandleFunc("POST /rest/{call}", s.music)
	m.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, errors.New("the idelia server doesn't know this. It may be older than idelia here"))
	})
	page := http.HandlerFunc(noPage)
	if s.o.Web != "" {
		page = Page(s.o.Web).ServeHTTP
	}
	m.Handle("/", page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		ok, done := allowed(w, r)
		if !ok {
			fail(w, http.StatusForbidden, errors.New("this site may not use the server"))
		}
		if !ok || done {
			return
		}
		m.ServeHTTP(w, r)
	})
}

func (s *Server) changed(w http.ResponseWriter, err error) {
	if err == nil {
		s.add(Job{Lists: true, Hand: true})
	}
	answer(w, nil, err)
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	var q api.Joining
	if !read(w, r, mostOther, &q) {
		return
	}
	name := nameOf(q.Name)
	d, err := s.devs.pair(q.Code, name, q.May)
	if err != nil {
		s.log.Print("a device wasn't paired: ", err)
		fail(w, http.StatusForbidden, err)
		return
	}
	s.log.Printf("%q is paired", name)
	if d.can(api.MayWanted) {
		s.add(Job{Hand: true})
	}
	answer(w, api.Joined{Key: d.Key}, nil)
}

// nameOf returns a device's name as it is shown.
func nameOf(said string) string {
	name := []rune(strings.TrimSpace(music.Printable(said)))
	if name = name[:min(len(name), 60)]; len(name) == 0 {
		return "a device"
	}
	return string(name)
}

func (s *Server) sync(w http.ResponseWriter, r *http.Request, _ device) {
	var q share.Request
	if !read(w, r, mostSync, &q) {
		return
	}
	making := s.making() // before looking, so that no lists are missed
	a, j, err := s.o.Keeper.Sync(r.Context(), q)
	if err != nil {
		answer(w, nil, err)
		return
	}
	s.add(j)
	a.Server, a.Making = s.devs.kept.Server, making || j.Lists
	answer(w, a, nil)
}

// read takes a request's content, or answers why not.
func read(w http.ResponseWriter, r *http.Request, most int64, into any) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
	if err == nil && api.Decode(b, into) != nil {
		err = errors.New("this isn't a message from idelia")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err)
	}
	return err == nil
}

func answer(w http.ResponseWriter, v any, err error) {
	switch {
	case err != nil:
		fail(w, http.StatusUnprocessableEntity, err)
	case v == nil:
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(api.Failure{Error: err.Error()})
}
