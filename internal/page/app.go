package page

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/member"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui"
)

// App is idelia in a page, without what only the browser can do.
type App struct {
	Kept    Kept
	Name    string // the browser's, for the list of devices
	Servers Servers

	mu sync.Mutex
	at *api.Client    // the idelia server; nil without one
	as *member.Member // the same
}

// Options returns those for the screens, given the address of the idelia
// server that the page is from, if it is from one. The caller adds the player
// and the pictures.
func (a *App) Options(ctx context.Context, from string) (ui.Options, error) {
	c, err := a.Kept.Config()
	if err != nil {
		return ui.Options{}, err
	}
	c = refresh(ctx, c)
	s, err := a.sharing(c)
	if err != nil {
		return ui.Options{}, err
	}
	codes := false
	if at := cmp.Or(c.Server.URL, from); at != "" && c.Server.Key == "" {
		codes = onlyCodes(ctx, at)
	}
	return ui.Options{Config: c, OnlyServers: true, Sharing: s, Share: a.sharing, Pair: a.pair, Similar: a.similar,
		Page: &ui.Page{Server: from, Stays: a.Kept.Stays, Stay: a.Kept.Stay, SignIn: a.signIn, OnlyCodes: codes}, Open: a.Servers.open, Lyrics: a.Servers.lyrics}, nil
}

// onlyCodes reports whether an idelia server says that it takes no login.
func onlyCodes(ctx context.Context, at string) bool {
	x, err := api.At(at, "")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return !x.Entry(ctx).Login
}

// refresh gets the server's libraries, which another device may have changed.
// Without an answer, those from before stay.
func refresh(ctx context.Context, c config.Config) config.Config {
	if c.Server.URL == "" || c.Server.Key == "" {
		return c
	}
	x, err := api.At(c.Server.URL, c.Server.Key)
	if err != nil {
		return c
	}
	has, err := x.Setup(ctx)
	if err != nil && !errors.Is(err, api.ErrKey) {
		return c
	}
	c.Libraries = slices.DeleteFunc(slices.Clone(c.Libraries), func(l config.Library) bool { return l.URL == c.Server.URL })
	if err != nil {
		c.Server.Key = "" // it asks for a code
		return c
	}
	c.Libraries = append(c.Libraries, ui.Through(c.Server, has.Libraries)...)
	return c
}

func (a *App) sharing(c config.Config) (ui.Sharing, error) {
	s := ui.Sharing{Save: a.Kept.Save}
	copied := shared{a.Kept}
	if c.Server.URL == "" || c.Server.Key == "" {
		a.use(nil, nil)
		return s, copied.forget()
	}
	x, err := api.At(c.Server.URL, c.Server.Key)
	if err != nil {
		return s, err
	}
	s.Server = x
	m := member.Join(member.Options{Send: x.Sync, Store: copied, Name: a.Name, Has: share.Shared{Suggestions: &c.Suggestions}})
	a.use(x, m)
	m.Share(&s)
	return s, nil
}

func (a *App) use(x *api.Client, m *member.Member) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.as != nil {
		a.as.Close()
	}
	a.at, a.as = x, m
}

func (a *App) pair(ctx context.Context, address, code string) (config.Server, error) {
	return a.join(address, func(c *api.Client) error { return c.Pair(ctx, code, a.Name) })
}

func (a *App) signIn(ctx context.Context, address, user, password string) (config.Server, error) {
	return a.join(address, func(c *api.Client) error { return c.SignIn(ctx, user, password, a.Name) })
}

func (a *App) join(address string, how func(*api.Client) error) (config.Server, error) {
	c, err := api.At(address, "")
	if err != nil {
		return config.Server{}, err
	}
	if err := how(c); err != nil {
		return config.Server{}, err
	}
	return config.Server{URL: c.Address(), Key: c.Key()}, nil
}

// similar asks the idelia server, as ListenBrainz may not answer pages.
func (a *App) similar(ctx context.Context, mbid string) ([]string, error) {
	a.mu.Lock()
	x := a.at
	a.mu.Unlock()
	if x == nil {
		return nil, errors.New("this needs an idelia server")
	}
	return x.Similar(ctx, mbid)
}

// Browser returns a name for a browser, from what it says about itself.
func Browser(agent string) string {
	name, on := "Browser", ""
	for _, x := range [][2]string{{"Firefox/", "Firefox"}, {"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(agent, x[0]) {
			name = x[1]
			break
		}
	}
	for _, x := range [][2]string{{"Windows", "Windows"}, {"Mac OS", "a Mac"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}} {
		if strings.Contains(agent, x[0]) {
			on = " on " + x[1]
			break
		}
	}
	return name + on
}

// Servers finds the server of a track. One stays known after its removal, for
// what is still in the queue.
type Servers struct {
	mu  sync.Mutex
	all map[string]*subsonic.Client
}

func (s *Servers) open(l config.Library) (music.Library, error) {
	c, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
	if err != nil {
		return nil, err
	}
	c = c.In(l.Folder)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.all == nil {
		s.all = map[string]*subsonic.Client{}
	}
	s.all[l.Name] = c
	return c, nil
}

func (s *Servers) of(t music.Track) (*subsonic.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.all[t.Library]; c != nil {
		return c, nil
	}
	return nil, errors.New("its library is gone")
}

// Source returns a track's address.
func (s *Servers) Source(t music.Track) (string, error) {
	c, err := s.of(t)
	if err != nil {
		return "", err
	}
	return c.Source(t)
}

// Check returns why a track's server can't be used, or nil.
func (s *Servers) Check(t music.Track) error {
	c, err := s.of(t)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return c.Check(ctx)
}

// Report tells the server that a track plays or was played.
func (s *Servers) Report(t music.Track, played bool, at time.Time) error {
	c, err := s.of(t)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if played {
		return c.Played(ctx, t.ID, at)
	}
	return c.Playing(ctx, t.ID)
}

// Cover returns the file with a track's cover.
func (s *Servers) Cover(ctx context.Context, t music.Track) ([]byte, error) {
	c, err := s.of(t)
	if err != nil {
		return nil, err
	}
	return c.Cover(ctx, t)
}

func (s *Servers) lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error) {
	c, err := s.of(t)
	if err != nil {
		return nil, err
	}
	return c.Lyrics(ctx, t)
}
