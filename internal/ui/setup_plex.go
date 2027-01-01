package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
)

const (
	plexEvery  = 2 * time.Second // between looks whether the code was typed
	plexAnswer = 20 * time.Second
	plexKnock  = 4 * time.Second // for a server at one of its addresses
	plexRows   = 5               // places shown at a time
)

// plexStep is how far signing in to Plex is.
type plexStep int

const (
	plexStart   plexStep = iota
	plexCode             // the user types it on Plex's page
	plexPlaces           // there are several
	plexAddress          // none of the addresses that Plex knows works
)

// plexSetup is the part of setup for Plex.
type plexSetup struct {
	account plex.Account
	code    plex.Code
	token   string
	hosts   []plex.Host
	step    plexStep
	places  []plexPlace
	at      int
}

// plexPlace is where music is: a server, or one of its libraries.
type plexPlace struct {
	host            plex.Host
	address, folder string
}

func (p plexPlace) String() string {
	if p.folder == "" {
		return p.host.Name + " · all music"
	}
	return p.host.Name + " · " + p.folder
}

// plexMsg is an answer of plex.tv, or of a server.
type plexMsg struct {
	seq    int
	err    error
	code   plex.Code // a new one
	look   bool      // it is time to look whether the code was typed
	token  string
	hosts  []plex.Host
	places []plexPlace
}

// ask runs something that the user waits for and can stop.
func (s *setup) ask(f func(context.Context) plexMsg) tea.Cmd {
	s.stop()
	ctx, cancel := context.WithTimeout(context.Background(), plexAnswer)
	s.cancel = cancel
	s.seq++
	seq := s.seq
	return func() tea.Msg {
		defer cancel()
		m := f(ctx)
		if errors.Is(m.err, context.DeadlineExceeded) {
			m.err = errors.New("that took too long")
		}
		m.seq = seq
		return m
	}
}

// plexBegin gets a code, for a device that Plex doesn't know yet.
func (s *setup) plexBegin() tea.Cmd {
	s.px = plexSetup{account: s.plexAt(plex.NewDevice())}
	s.say("Asking plex.tv for a code…", false)
	account := s.px.account
	return s.ask(func(ctx context.Context) (m plexMsg) { m.code, m.err = account.Begin(ctx); return m })
}

// plexFrom sets the step, and its first field.
func (s *setup) plexFrom(step plexStep) {
	s.px.step = step
	s.setFocus(s.fields()[0])
}

func (s *setup) plexFields() []field {
	switch s.px.step {
	case plexCode:
		return []field{fieldAdd, fieldCancel}
	case plexPlaces:
		return []field{fieldPlace, fieldAdd, fieldCancel}
	case plexAddress:
		return []field{fieldAddress, fieldAdd, fieldCancel}
	}
	return []field{fieldKind, fieldAdd, fieldCancel}
}

// plexAnswer goes on after an answer. At the end it returns the library.
func (s *setup) plexAnswer(m plexMsg) (*config.Library, tea.Cmd) {
	if m.seq != s.seq || s.cancel == nil {
		return nil, nil
	}
	s.stop()
	p := &s.px
	account, code := p.account, p.code
	switch {
	case errors.Is(m.err, plex.ErrExpired):
		s.plexFrom(plexStart)
		s.setFocus(fieldAdd)
		s.say("Nobody typed the code in time. Get a new one.", true)
	case m.err != nil && p.step == plexCode && m.token == "" && !errors.Is(m.err, music.ErrRefused):
		// The connection may come back before the code ends.
		s.say(m.err.Error(), true)
		return nil, s.plexWait()
	case m.err != nil:
		if p.step == plexCode {
			s.plexFrom(plexStart)
			s.setFocus(fieldAdd)
		}
		s.say(m.err.Error(), true)
	case m.code.Text != "":
		p.code = m.code
		s.plexFrom(plexCode)
		s.say("Waiting until you have typed the code…", false)
		return nil, tea.Batch(s.plexWait(), s.plexOpen())
	case m.look:
		return nil, s.ask(func(ctx context.Context) (m plexMsg) {
			if m.token, m.err = account.Typed(ctx, code); m.err != nil || m.token == "" {
				return m
			}
			return plexLook(ctx, account, m.token)
		})
	case m.token == "":
		s.say("Waiting until you have typed the code…", false)
		return nil, s.plexWait()
	default:
		p.token, p.hosts, p.places, p.at = m.token, m.hosts, m.places, 0
		switch len(p.places) {
		case 0:
			s.plexFrom(plexAddress)
			s.say("You are signed in, but idelia can't reach your server. Type its address.", true)
		case 1:
			return s.plexLibrary(), nil
		default:
			s.plexFrom(plexPlaces)
			s.say("", false)
		}
	}
	return nil, nil
}

// plexWait looks after a while whether the code was typed.
func (s *setup) plexWait() tea.Cmd {
	s.seq++
	seq := s.seq
	s.cancel = func() {}
	return tea.Tick(plexEvery, func(time.Time) tea.Msg { return plexMsg{seq: seq, look: true} })
}

func (s *setup) plexOpen() tea.Cmd {
	open := s.open
	return func() tea.Msg {
		if open != nil {
			_ = open(plex.Link) // the address is on the screen, too
		}
		return nil
	}
}

// plexLook finds the user's servers, where they answer, and their libraries.
func plexLook(ctx context.Context, a plex.Account, token string) plexMsg {
	m := plexMsg{token: token}
	if m.hosts, m.err = a.Hosts(ctx, token); m.err != nil {
		return m
	}
	if len(m.hosts) == 0 {
		m.err = errors.New("your Plex account has no server of your own")
		return m
	}
	for _, h := range m.hosts {
		if at := plexReach(ctx, h); at != "" {
			ps, err := plexMusic(ctx, a, h, at)
			if err != nil && len(m.hosts) == 1 {
				m.err = err
			}
			m.places = append(m.places, ps...)
		}
	}
	return m
}

// plexReach returns the best address at which a server answers, or "".
func plexReach(ctx context.Context, h plex.Host) string {
	ctx, cancel := context.WithTimeout(ctx, plexKnock)
	defer cancel()
	type answer struct{ ok chan bool }
	as := make([]answer, len(h.Addresses))
	for i, at := range h.Addresses {
		as[i].ok = make(chan bool, 1)
		go func() { id, err := plex.Is(ctx, at); as[i].ok <- err == nil && id == h.ID }()
	}
	for i := range as {
		if <-as[i].ok {
			return h.Addresses[i]
		}
	}
	return ""
}

// plexMusic returns a server's libraries with music, and before them all
// together if there are several.
func plexMusic(ctx context.Context, a plex.Account, h plex.Host, at string) ([]plexPlace, error) {
	x := plex.NewAccess(a, h.ID, "")
	x.Start(h.Token)
	c, err := plex.New(h.Name, at, x)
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
	out := []plexPlace{{host: h, address: at}}
	if len(names) > 1 {
		for _, n := range names {
			out = append(out, plexPlace{h, at, n})
		}
	}
	return out, nil
}

// plexTyped tries an address that the user has typed.
func (s *setup) plexTyped() tea.Cmd {
	at, err := plex.CleanAddress(s.inputs[fieldAddress].Value())
	if err != nil {
		return s.wrong(fieldAddress, err.Error())
	}
	s.say("Looking for your server…", false)
	p := s.px
	return s.ask(func(ctx context.Context) plexMsg {
		m := plexMsg{token: p.token, hosts: p.hosts}
		id, err := plex.Is(ctx, at)
		if err != nil {
			m.err = err
			return m
		}
		i := slices.IndexFunc(p.hosts, func(h plex.Host) bool { return h.ID == id })
		if i < 0 {
			m.err = errors.New("this Plex server isn't one of yours")
			return m
		}
		m.places, m.err = plexMusic(ctx, p.account, p.hosts[i], at)
		return m
	})
}

// plexLibrary returns the library for the place that is chosen.
func (s *setup) plexLibrary() *config.Library {
	p := s.px.places[s.px.at]
	name := p.host.Name
	if p.folder != "" {
		name = p.folder
	}
	d := s.px.account.Device
	return &config.Library{Name: name, Type: config.TypePlex, URL: p.address, Folder: p.folder, Host: p.host.ID, Device: d.ID, Key: d.Key}
}

// plexKey handles a key while Plex is chosen. handled is false for those that
// do the same as with other kinds.
func (s *setup) plexKey(k string) (cmd tea.Cmd, handled bool) {
	waiting := s.cancel != nil
	switch {
	case k == "esc" && (waiting || s.px.step != plexStart), k == "enter" && s.focus == fieldCancel && s.px.step != plexStart:
		s.stop()
		s.plexFrom(plexStart)
		s.say("Stopped", false)
		return nil, true
	case k == "enter" && s.px.step == plexCode && s.focus == fieldAdd:
		return s.plexOpen(), true
	case waiting && s.px.step == plexCode:
		return nil, false // the buttons work meanwhile
	case waiting:
		return nil, true
	case s.focus == fieldPlace && (k == "up" || k == "down"):
		to := s.px.at + map[string]int{"up": -1, "down": 1}[k]
		if to < 0 || to >= len(s.px.places) {
			return nil, false // to the next field
		}
		s.px.at = to
		return nil, true
	case k == "enter" && (s.focus == fieldAdd || s.focus == fieldPlace || s.focus == fieldAddress):
		switch s.px.step {
		case plexStart:
			return s.plexBegin(), true
		case plexAddress:
			return s.plexTyped(), true
		case plexPlaces:
			lib := s.plexLibrary()
			s.seq++
			s.cancel = func() {}
			seq := s.seq
			return func() tea.Msg { return checkedMsg{seq: seq, lib: *lib} }, true
		}
	}
	return nil, false
}

// plexView returns the lines between the kind and the message, what there is
// to say, and the name of the first button.
func (s *setup) plexView(label func(string) string, pick func(string, bool) string, strong func(string) string) (lines []string, note, done string) {
	p := s.px
	switch p.step {
	case plexCode:
		return []string{label("Code") + strong(strings.Join(strings.Split(p.code.Text, ""), " ")), label("Type it at") + strong(strings.TrimPrefix(plex.Link, "https://")), ""}, "", "Open the page"
	case plexPlaces:
		from := max(0, min(p.at-plexRows/2, len(p.places)-plexRows))
		for i := from; i < min(from+plexRows, len(p.places)); i++ {
			head := ""
			if i == from {
				head = "Music"
			}
			lines = append(lines, label(head)+pick(ansi.Truncate(p.places[i].String(), 42, "…"), i == p.at))
		}
		return lines, "Choose what idelia shows. You can add the others later.", "Add"
	case plexAddress:
		return []string{label("Address") + s.inputs[fieldAddress].View(), "", ""}, "", "Add"
	}
	return []string{"", "", ""}, "You sign in on Plex's own page with a code. idelia never sees the password.", "Get a code"
}
