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
	"strings"
	"sync"
	"syscall/js"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/player"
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
	a := &page.App{Kept: page.Kept{Tab: storage("sessionStorage"), Browser: storage("localStorage")},
		Name: page.Browser(window.Get("navigator").Get("userAgent").String())}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	o, err := a.Options(ctx, home(ctx))
	if err != nil {
		return err
	}
	saved := player.Saved{Volume: player.MaxVolume}
	if b := a.Kept.Queue(); len(b) > 0 {
		_ = json.Unmarshal(b, &saved) // a damaged queue is no reason not to start
	}
	way := window.Get("URLSearchParams").New(window.Get("location").Get("search")).Call("get", "way")
	d := newDeck(way.IsNull() || way.String() != "elements")
	from := &a.Servers
	p := player.New(player.Options{Deck: d, Source: from.Source, Check: from.Check, Report: from.Report}, saved)
	defer p.Close()

	o.Player, o.Reach = p, reach
	o.Keep = func() error {
		b, err := json.Marshal(p.Saved())
		if err != nil {
			return err
		}
		return a.Kept.SaveQueue(b)
	}
	o.Cover = func(ctx context.Context, t music.Track) (image.Image, error) {
		b, err := from.Cover(ctx, t)
		if err != nil {
			return nil, err
		}
		img, err := cover.Decode(b)
		if err != nil {
			return nil, err
		}
		return picture{img, b}, nil
	}
	o.Look = theme.Terminal{Dark: true, Colours: colorprofile.TrueColor}
	o.CoversBest, o.Shower, o.Terminal = cover.Pictures, pictures{term}, io.Discard
	o.OpenLink = func(link string) error {
		window.Call("open", link, "_blank", "noopener,noreferrer") // that never says whether it worked
		return nil
	}
	screens, err := ui.New(o)
	if err != nil {
		return err
	}
	in := newInput()
	program := tea.NewProgram(screens, tea.WithInput(in), tea.WithOutput(screen{term}), tea.WithoutSignals(),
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

// home returns the address of the idelia server that the page is from, or
// nothing if it is from elsewhere.
func home(ctx context.Context) string {
	at := window.Get("location").Get("origin").String()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, at+"/api/health", nil)
	if err != nil {
		return ""
	}
	a, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return ""
	}
	b, _ := io.ReadAll(a.Body)
	if a.StatusCode != http.StatusOK || strings.TrimSpace(string(b)) != "{}" {
		return ""
	}
	return at
}

// storage is one of the browser's two.
type storage string

func (s storage) Get(name string) string {
	if v := window.Get(string(s)).Call("getItem", "idelia."+name); v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

func (s storage) Set(name, text string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the browser has no room to keep it")
		}
	}()
	if text == "" {
		window.Get(string(s)).Call("removeItem", "idelia."+name)
	} else {
		window.Get(string(s)).Call("setItem", "idelia."+name, text)
	}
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
