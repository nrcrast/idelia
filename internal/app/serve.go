package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/server"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/suggest"
)

const loginLimit = 20 * time.Second

const serveHelp = `idelia serve keeps what your devices share: wishes, what you said about
suggestions, stations, and the week's list. It runs until it is stopped, on a
computer that is always on; docs/server.md tells how to set it up.

  --listen ADDRESS  where it answers (localhost:4534; :4534 for all networks)
  --data FOLDER     where it keeps everything ($IDELIA_DATA, or
                    ~/.local/state/idelia/server)
  --web FOLDER      the web player's files ($IDELIA_WEB); without them, there is
                    no web player

idelia pair shows a code that gives one device access. Type it in idelia:
settings, idelia server. idelia pair --plugin shows one for a
plugin, a program of your own. docs/plugins.md tells what it can do.
`

// ServeOptions configures Serve and Pair.
type ServeOptions struct {
	Version      string
	ListenBrainz *listenbrainz.Client // default: the public service
	Now          func() time.Time     // default: time.Now
	Every        time.Duration        // how often lists may be due; default an hour
	Out          io.Writer
	Web          string // the web player's folder; empty for none
	PlexAt       string // plex.tv's address, for tests
}

// dataFolder reads the arguments of serve and pair.
func dataFolder(name string, args []string, out io.Writer) (dir, listen, web string, plugin bool, err error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&dir, "data", os.Getenv("IDELIA_DATA"), "")
	if name == "serve" {
		fs.StringVar(&listen, "listen", "localhost:4534", "")
		fs.StringVar(&web, "web", os.Getenv("IDELIA_WEB"), "")
	}
	if name == "pair" {
		fs.BoolVar(&plugin, "plugin", false, "")
	}
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		_, _ = io.WriteString(out, serveHelp)
		return "", "", "", false, flag.ErrHelp
	case err != nil:
		return "", "", "", false, fmt.Errorf("%w; see idelia serve --help", err)
	case fs.NArg() > 0:
		return "", "", "", false, fmt.Errorf("%q isn't a setting; see idelia serve --help", fs.Arg(0))
	}
	if dir == "" {
		dir, err = statePath("server")
	}
	return dir, listen, web, plugin, err
}

// Serve runs "idelia serve" with its arguments, until ctx ends.
func Serve(ctx context.Context, o ServeOptions, args []string) error {
	dir, listen, web, _, err := dataFolder("serve", args, o.Out)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if web != "" {
		if _, err := os.Stat(filepath.Join(web, "index.html")); err != nil {
			return fmt.Errorf("the web player isn't in %s", web)
		}
		o.Web = web
	}
	s, err := NewServer(o, dir)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	return s.Run(ctx, l)
}

// NewServer returns the server that has its data in a folder.
func NewServer(o ServeOptions, dir string) (*server.Server, error) {
	if o.ListenBrainz == nil {
		o.ListenBrainz = listenbrainz.New(o.Version)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	k := keeper{config: filepath.Join(dir, "config.yaml"), dir: dir, cache: filepath.Join(dir, "cache"), listenBrainz: o.ListenBrainz, now: o.Now, plex: newPlexing(o.PlexAt)}
	return server.New(server.Options{Dir: dir, Keeper: k, Log: o.Out, Now: o.Now, Every: o.Every, Web: o.Web})
}

// Pair runs "idelia pair" with its arguments.
func Pair(o ServeOptions, args []string) error {
	dir, _, _, plugin, err := dataFolder("pair", args, o.Out)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	c, err := server.NewCode(dir, time.Now(), plugin)
	if err != nil {
		return err
	}
	where := "Type this code in idelia: settings (s), idelia server."
	if plugin {
		where = "Give this code and the server's address to the plugin."
	}
	_, err = fmt.Fprintf(o.Out, "%s\n\n%s It works once, for %d minutes.\n",
		c.Code, where, int(time.Until(c.Until).Round(time.Minute).Minutes()))
	return err
}

func (k keeper) Sync(ctx context.Context, q share.Request) (share.Reply, server.Job, error) {
	a, f, due, err := k.take(ctx, q)
	return f.answer(a, q), due, err
}

func (k keeper) Setup() (api.Setup, error) {
	s := api.Setup{Libraries: []api.Library{}}
	c, err := config.Load(k.config)
	if err != nil {
		return s, errors.New("the server's config can't be read")
	}
	s.ListenBrainz = c.ListenBrainz
	for _, l := range c.Libraries {
		if l.Type != config.TypeFolder {
			s.Libraries = append(s.Libraries, public(l))
		}
	}
	return s, nil
}

func (k keeper) Similar(ctx context.Context, mbid string) ([]string, error) {
	return suggest.Similar(ctx, k.listenBrainz, mbid)
}

// Library returns a library with its login.
func (k keeper) Library(name string) (config.Library, error) {
	c, err := config.Load(k.config)
	if err != nil {
		return config.Library{}, errors.New("the server's config can't be read")
	}
	i := slices.IndexFunc(c.Libraries, func(l config.Library) bool { return l.Type != config.TypeFolder && l.Name == name })
	if i < 0 {
		return config.Library{}, errors.New("the server has no such library")
	}
	return c.Libraries[i], nil
}

// SignIn has the music server check a login. Only the user whose login is kept
// here gets in, as what is shared is theirs.
func (k keeper) SignIn(ctx context.Context, x api.Login) error {
	c, err := config.Load(k.config)
	if err != nil {
		return errors.New("the server's config can't be read")
	}
	if !k.Entry().Login {
		return errors.New("the idelia server plays from Plex. Use a code from a paired device, or from “idelia pair”")
	}
	ls := slices.DeleteFunc(c.Libraries, func(l config.Library) bool { return l.Type != config.TypeSubsonic }) // has no login
	if len(ls) == 0 {
		return errors.New("the idelia server doesn't know your music server yet. Use a code from “idelia pair”")
	}
	ctx, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	tried := map[string]bool{}
	refused, s := error(subsonic.ErrRefused), x.Subsonic
	for _, l := range ls {
		if s == nil || !strings.EqualFold(l.User, s.User) || s.Salt == "" || s.Token == "" || tried[l.URL] {
			continue
		}
		tried[l.URL] = true
		sv, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: s.Salt, Token: s.Token})
		if err == nil {
			_, err = sv.Ping(ctx)
		}
		if err == nil {
			return nil
		}
		if !errors.Is(err, subsonic.ErrRefused) {
			refused = errors.New("the idelia server can't reach your music server. Use a code")
		}
	}
	return refused
}

// change changes the server's config.
func (k keeper) change(ctx context.Context, do func(*config.Config) error) error {
	return k.locked(ctx, "config.lock", func() error {
		c, err := config.Load(k.config)
		if err != nil {
			return errors.New("the server's config can't be read")
		}
		if err := do(&c); err != nil {
			return err
		}
		return config.Save(k.config, c)
	})
}

func (k keeper) SetUser(ctx context.Context, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("enter your ListenBrainz user name")
	}
	return k.change(ctx, func(c *config.Config) error { c.ListenBrainz = name; return nil })
}

func (k keeper) SetLibrary(ctx context.Context, l api.Library) error {
	address, err := subsonic.CleanAddress(l.URL)
	if err != nil {
		return err
	}
	if l.URL = address; l.Name == "" || l.User == "" && l.Token != "" {
		return errors.New("a library needs a name and a user")
	}
	is := func(x config.Library) bool { return x.Name == l.Name }
	if l.Token == "" {
		// A login is only for the address that it came with. Otherwise a device
		// could have it sent anywhere.
		c, err := config.Load(k.config)
		if err != nil {
			return errors.New("the server's config can't be read")
		}
		i := slices.IndexFunc(c.Libraries, is)
		if i < 0 || c.Libraries[i].Type != config.TypeSubsonic || c.Libraries[i].URL != l.URL || l.User != "" && c.Libraries[i].User != l.User {
			return errors.New("type the login again")
		}
		l.User, l.Salt, l.Token = c.Libraries[i].User, c.Libraries[i].Salt, c.Libraries[i].Token
	}
	sv, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
	if err != nil {
		return err
	}
	try, cancel := context.WithTimeout(ctx, loginLimit)
	defer cancel()
	if _, err := sv.Ping(try); err != nil {
		if try.Err() != nil {
			err = errors.New("it doesn't answer")
		}
		return fmt.Errorf("the idelia server can't use %s: %w", l.URL, err)
	}
	return k.change(ctx, func(c *config.Config) error {
		if i := slices.IndexFunc(c.Libraries, is); i >= 0 && c.Libraries[i].Type != config.TypeSubsonic {
			return errors.New("the idelia server has another kind of library with this name")
		} else if i >= 0 {
			c.Libraries[i] = l.Config()
		} else {
			c.Libraries = append(c.Libraries, l.Config())
		}
		return nil
	})
}
