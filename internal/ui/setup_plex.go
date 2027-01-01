package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/server/api"
)

const (
	plexEvery  = 2 * time.Second // between looks whether the code was typed
	plexAnswer = serverTime      // the idelia server tries for 20 seconds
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

// PlexSignIn lets a new device into the user's Plex account: this one, or the
// idelia server.
type PlexSignIn interface {
	Begin(ctx context.Context) (plex.Code, error)
	// Look reports whether the code was typed, and then where there is music.
	Look(ctx context.Context) (places []plex.Place, typed bool, err error)
	// At looks for the user's Plex server at an address.
	At(ctx context.Context, address string) ([]plex.Place, error)
	// Take returns the library for one of these places.
	Take(ctx context.Context, p plex.Place) (config.Library, error)
}

// serverPlex has an idelia server sign in, which keeps the access.
type serverPlex struct{ c *api.Client }

func (s serverPlex) Begin(ctx context.Context) (plex.Code, error) {
	x, err := s.c.PlexBegin(ctx)
	return plex.Code{Text: music.Printable(x.Code), Until: x.Until}, err
}

func (s serverPlex) Look(ctx context.Context) ([]plex.Place, bool, error) {
	x, err := s.c.PlexLook(ctx)
	if x.Error != "" {
		return nil, true, errors.New(music.Printable(x.Error)) // no use to wait for the code
	}
	return x.Places, x.Typed, err
}

func (s serverPlex) At(ctx context.Context, address string) ([]plex.Place, error) {
	x, err := s.c.PlexAt(ctx, address)
	return x.Places, err
}

func (s serverPlex) Take(ctx context.Context, p plex.Place) (config.Library, error) {
	l, err := s.c.PlexTake(ctx, p)
	return Through(config.Server{URL: s.c.Address(), Key: s.c.Key()}, []api.Library{l})[0], err
}

// plexSetup is the part of setup for Plex.
type plexSetup struct {
	in     PlexSignIn
	code   plex.Code
	step   plexStep
	places []plex.Place
	at     int
}

// plexMsg is an answer of plex.tv, or of a server.
type plexMsg struct {
	seq    int
	err    error
	code   plex.Code // a new one
	look   bool      // it is time to look whether the code was typed
	typed  bool
	places []plex.Place
	lib    *config.Library // the end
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
	s.px = plexSetup{in: s.plexNew()}
	s.say("Asking plex.tv for a code…", false)
	in := s.px.in
	return s.ask(func(ctx context.Context) (m plexMsg) { m.code, m.err = in.Begin(ctx); return m })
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
	if s.only {
		return []field{fieldAdd, fieldCancel}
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
	in := p.in
	switch {
	case m.lib != nil && m.err == nil:
		return m.lib, nil
	case errors.Is(m.err, plex.ErrExpired):
		s.plexFrom(plexStart)
		s.setFocus(fieldAdd)
		s.say("Nobody typed the code in time. Get a new one.", true)
	case m.err != nil && p.step == plexCode && !m.typed && !errors.Is(m.err, music.ErrRefused):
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
		return nil, s.ask(func(ctx context.Context) (m plexMsg) { m.places, m.typed, m.err = in.Look(ctx); return m })
	case !m.typed:
		s.say("Waiting until you have typed the code…", false)
		return nil, s.plexWait()
	default:
		p.places, p.at = m.places, 0
		switch len(p.places) {
		case 0:
			s.plexFrom(plexAddress)
			s.say("You are signed in, but "+s.who()+" can't reach your server. Type its address.", true)
		case 1:
			return nil, s.plexTake()
		default:
			s.plexFrom(plexPlaces)
			s.say("", false)
		}
	}
	return nil, nil
}

// who is the one that signs in.
func (s *setup) who() string {
	if _, ok := s.px.in.(serverPlex); ok {
		return "the idelia server"
	}
	return "idelia"
}

// plexTake makes a library of the place that is chosen.
func (s *setup) plexTake() tea.Cmd {
	in, p := s.px.in, s.px.places[s.px.at]
	return s.ask(func(ctx context.Context) (m plexMsg) {
		l, err := in.Take(ctx, p)
		m.lib, m.err = &l, err
		return m
	})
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

// plexTyped tries an address that the user has typed.
func (s *setup) plexTyped() tea.Cmd {
	at, err := plex.CleanAddress(s.inputs[fieldAddress].Value())
	if err != nil {
		return s.wrong(fieldAddress, err.Error())
	}
	s.say("Looking for your server…", false)
	in := s.px.in
	return s.ask(func(ctx context.Context) plexMsg {
		ps, err := in.At(ctx, at)
		return plexMsg{places: ps, typed: true, err: err}
	})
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
			return s.plexTake(), true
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
	note = "You sign in on Plex's own page with a code. idelia never sees the password."
	if s.only || s.via != nil {
		note = "The idelia server gets its own access. You sign in on Plex's page with a code. idelia never sees the password."
	}
	return []string{"", "", ""}, note, "Get a code"
}
