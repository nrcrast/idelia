package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

const (
	fieldAddress = iota
	fieldUser
	fieldPassword
	fieldConnect
	fieldQuit
	fieldCount
)

// setup asks for a server on the first start.
type setup struct {
	theme  theme.Theme
	inputs [3]textinput.Model
	focus  int
	cancel context.CancelFunc // ends signing in; nil when not
	seq    int                // tells its answer from an earlier one's
	msg    string
	isErr  bool
	w, h   int
}

// signedInMsg is the result of signing in.
type signedInMsg struct {
	seq int
	lib config.Library
	err error
}

func newSetup(th theme.Theme, static bool) *setup {
	s := &setup{theme: th}
	for i, hint := range []string{"https://music.example.com or nas:4533", "", ""} {
		in := textinput.New()
		in.Prompt, in.Placeholder, in.CharLimit, in.Width = "", hint, 512, 44
		if static {
			in.Cursor.SetMode(cursor.CursorStatic)
		}
		s.inputs[i] = in
	}
	s.inputs[fieldPassword].EchoMode = textinput.EchoPassword
	s.setFocus(fieldAddress)
	return s
}

func (s *setup) setFocus(f int) {
	s.focus = (f + fieldCount) % fieldCount
	for i := range s.inputs {
		if i == s.focus {
			s.inputs[i].Focus()
		} else {
			s.inputs[i].Blur()
		}
	}
}

func (s *setup) say(text string, isErr bool) { s.msg, s.isErr = text, isErr }

// connect signs in with what was typed.
func (s *setup) connect() tea.Cmd {
	address, err := subsonic.CleanAddress(s.inputs[fieldAddress].Value())
	if err != nil {
		s.say(err.Error(), true)
		s.setFocus(fieldAddress)
		return nil
	}
	user, password := strings.TrimSpace(s.inputs[fieldUser].Value()), s.inputs[fieldPassword].Value()
	if user == "" {
		s.say("enter your user name", true)
		s.setFocus(fieldUser)
		return nil
	}
	if password == "" {
		s.say("enter your password", true)
		s.setFocus(fieldPassword)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	s.cancel = cancel
	s.seq++
	seq := s.seq
	s.say("Signing in…", false)
	return func() tea.Msg {
		cred := subsonic.NewCredentials(user, password)
		lib := config.Library{Name: "Server", Type: config.TypeSubsonic, URL: address, User: user, Salt: cred.Salt, Token: cred.Token}
		c, err := subsonic.New(lib.Name, address, cred)
		if err != nil {
			return signedInMsg{seq, lib, err}
		}
		kind, err := c.Ping(ctx)
		if kind != "" {
			lib.Name = strings.ToUpper(kind[:1]) + kind[1:]
		}
		return signedInMsg{seq, lib, err}
	}
}

// signedIn deals with the answer, and reports whether it worked.
func (s *setup) signedIn(m signedInMsg) bool {
	if m.seq != s.seq || s.cancel == nil {
		return false
	}
	s.stop()
	if m.err == nil {
		return true
	}
	s.say(m.err.Error(), true)
	if errors.Is(m.err, subsonic.ErrRefused) {
		s.inputs[fieldPassword].SetValue("")
		s.setFocus(fieldPassword)
	}
	return false
}

func (s *setup) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *setup) key(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	if s.cancel != nil {
		if k == "esc" {
			s.stop()
			s.say("Stopped", false)
		}
		return nil
	}
	switch k {
	case "esc":
		return tea.Quit
	case "tab", "down":
		s.setFocus(s.focus + 1)
		return nil
	case "shift+tab", "up":
		s.setFocus(s.focus - 1)
		return nil
	case "left", "right":
		if s.focus >= fieldConnect {
			s.setFocus(fieldConnect + fieldQuit - s.focus)
			return nil
		}
	case "enter":
		switch s.focus {
		case fieldAddress, fieldUser:
			s.setFocus(s.focus + 1)
			return nil
		case fieldQuit:
			return tea.Quit
		}
		return s.connect()
	}
	return s.input(msg)
}

// input passes a message to the focused field.
func (s *setup) input(msg tea.Msg) tea.Cmd {
	if s.focus >= len(s.inputs) {
		return nil
	}
	var cmd tea.Cmd
	s.inputs[s.focus], cmd = s.inputs[s.focus].Update(msg)
	return cmd
}

func (s *setup) view() string {
	th := s.theme
	fg := func(c lipgloss.TerminalColor) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	button := func(text string, i int) string {
		if s.focus == i {
			return lipgloss.NewStyle().Foreground(th.SelectedFg).Background(th.SelectedBg).Render("[ " + text + " ]")
		}
		return fg(th.Fg).Render("[ " + text + " ]")
	}
	const w = 58
	status := ""
	switch {
	case s.msg != "" && s.isErr:
		status = fg(th.Error).Width(w).Render("✕ " + s.msg)
	case s.msg != "":
		status = fg(th.Muted).Width(w).Render(s.msg)
	case subsonic.Exposed(s.inputs[fieldAddress].Value()):
		status = fg(th.Warning).Width(w).Render("This address has no https, so others on the way could read what is sent and use your account.")
	}
	label := fg(th.Fg).Width(12)
	body := strings.Join([]string{
		wordmark(th),
		"",
		fg(th.Muted).Render("Connect to Navidrome or another Subsonic server."),
		"",
		label.Render("Address") + s.inputs[fieldAddress].View(),
		label.Render("User name") + s.inputs[fieldUser].View(),
		label.Render("Password") + s.inputs[fieldPassword].View(),
		"",
		fg(th.Muted).Width(w).Render("The password itself isn't saved."),
		"",
		status,
		"",
		button("Connect", fieldConnect) + "  " + button("Quit", fieldQuit),
	}, "\n")
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(th.FocusBorder).Padding(1, 3).Render(body)
	return lipgloss.Place(s.w, s.h, lipgloss.Center, lipgloss.Center, box)
}
