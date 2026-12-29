//go:build js

// Command idelia-page is idelia in a browser, for web/index.html.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"net/http"
	"sync"
	"syscall/js"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"gopkg.in/yaml.v3"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

func main() {
	why := ""
	if err := run(); err != nil {
		why = "idelia stopped: " + err.Error() + "."
	}
	window.Get("idelia").Call("ended", why)
}

func run() error {
	http.DefaultTransport = transport{}

	term := window.Get("idelia")
	var c config.Config
	if err := yaml.Unmarshal([]byte(kept("config")), &c); err != nil {
		return err
	}
	saved := player.Saved{Volume: player.MaxVolume}
	if s := kept("queue"); s != "" {
		_ = json.Unmarshal([]byte(s), &saved) // a damaged queue is no reason not to start
	}
	from := &servers{all: map[string]*subsonic.Client{}}
	way := window.Get("URLSearchParams").New(window.Get("location").Get("search")).Call("get", "way")
	d := newDeck(way.IsNull() || way.String() != "elements")
	p := player.New(player.Options{Deck: d, Source: from.source, Check: from.check, Report: from.report}, saved)
	defer p.Close()

	a, err := ui.New(ui.Options{
		Config: c, OnlyServers: true, Player: p,
		Save: func(c config.Config) error {
			b, err := yaml.Marshal(c)
			if err != nil {
				return err
			}
			return keep("config", b)
		},
		Keep: func() error {
			b, err := json.Marshal(p.Saved())
			if err != nil {
				return err
			}
			return keep("queue", b)
		},
		Open:       from.open,
		Reach:      reach,
		Cover:      from.cover,
		Lyrics:     from.lyrics,
		Look:       theme.Terminal{Dark: true, Colours: colorprofile.TrueColor},
		CoversBest: cover.Pictures,
		Shower:     pictures{term},
		Terminal:   io.Discard,
		OpenLink: func(link string) error {
			window.Call("open", link, "_blank", "noopener,noreferrer") // that never says whether it worked
			return nil
		},
	})
	if err != nil {
		return err
	}
	in := newInput()
	program := tea.NewProgram(a, tea.WithInput(in), tea.WithOutput(screen{term}), tea.WithoutSignals(),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}), tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithWindowSize(term.Get("cols").Int(), term.Get("rows").Int()))
	sizes := make(chan tea.WindowSizeMsg, 1)
	resize := func(w, h int) {
		select {
		case <-sizes: // only the last one matters
		default:
		}
		sizes <- tea.WindowSizeMsg{Width: w, Height: h}
	}
	term.Set("input", js.FuncOf(func(_ js.Value, args []js.Value) any { in.add(args[0].String()); return nil }))
	term.Set("resize", js.FuncOf(func(_ js.Value, args []js.Value) any { resize(args[0].Int(), args[1].Int()); return nil }))
	go func() {
		for s := range sizes {
			program.Send(s)
		}
	}()
	_, err = program.Run()
	return err
}

// The tab keeps the login, the settings and the queue until it is closed.

func kept(name string) string {
	if v := window.Get("sessionStorage").Call("getItem", "idelia."+name); v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func keep(name string, b []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the browser has no room to keep it")
		}
	}()
	window.Get("sessionStorage").Call("setItem", "idelia."+name, string(b))
	return nil
}

// reaching holds what was last known, as screens can't wait for the browser.
var reaching struct {
	sync.Mutex
	page func(string) (string, bool)
}

func reach(address string) (string, bool) {
	reaching.Lock()
	defer reaching.Unlock()
	if reaching.page == nil {
		return "", false
	}
	return reaching.page(address)
}

// watchReach follows what the page may reach.
func watchReach() {
	for {
		p := here()
		reaching.Lock()
		reaching.page = p.Reach
		reaching.Unlock()
		time.Sleep(time.Second)
	}
}

func init() { go watchReach() }

// screen passes what is drawn on to the page's terminal.
type screen struct{ term js.Value }

func (s screen) Write(b []byte) (int, error) {
	s.term.Call("write", toJS(b))
	return len(b), nil
}

// input gives Bubble Tea what is typed. The page never waits for it.
type input struct {
	mu   sync.Mutex
	more chan struct{}
	have []byte
}

func newInput() *input { return &input{more: make(chan struct{}, 1)} }

func (in *input) add(s string) {
	in.mu.Lock()
	in.have = append(in.have, s...)
	in.mu.Unlock()
	select {
	case in.more <- struct{}{}:
	default:
	}
}

func (in *input) Read(b []byte) (int, error) {
	for {
		in.mu.Lock()
		n := copy(b, in.have)
		in.have = in.have[n:]
		in.mu.Unlock()
		if n > 0 {
			return n, nil
		}
		<-in.more
	}
}

// servers finds the server of a track. One stays known after its removal, for
// what is still in the queue.
type servers struct {
	mu  sync.Mutex
	all map[string]*subsonic.Client
}

func (s *servers) open(l config.Library) (music.Library, error) {
	c, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
	if err != nil {
		return nil, err
	}
	c = c.In(l.Folder)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all[l.Name] = c
	return c, nil
}

func (s *servers) of(t music.Track) (*subsonic.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.all[t.Library]; c != nil {
		return c, nil
	}
	return nil, errors.New("its library is gone")
}

func (s *servers) source(t music.Track) (string, error) {
	c, err := s.of(t)
	if err != nil {
		return "", err
	}
	return c.Source(t)
}

func (s *servers) check(t music.Track) error {
	c, err := s.of(t)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return c.Check(ctx)
}

func (s *servers) report(t music.Track, played bool, at time.Time) error {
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

func (s *servers) cover(ctx context.Context, t music.Track) (image.Image, error) {
	c, err := s.of(t)
	if err != nil {
		return nil, err
	}
	b, err := c.Cover(ctx, t)
	if err != nil {
		return nil, err
	}
	img, err := cover.Decode(b)
	if err != nil {
		return nil, err
	}
	return picture{img, b}, nil
}

func (s *servers) lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error) {
	c, err := s.of(t)
	if err != nil {
		return nil, err
	}
	return c.Lyrics(ctx, t)
}
