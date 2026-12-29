package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/local"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

type field int

const (
	fieldKind field = iota
	fieldAddress
	fieldUser
	fieldPassword
	fieldFolder
	fieldAdd
	fieldCancel
	fieldCount
)

// setup asks for a library: on the first start, and to add another one.
type setup struct {
	theme theme.Theme
	// servers leaves folders out, and reach says what to expect of an address
	// (see Options).
	servers bool
	reach   func(string) (string, bool)
	first   bool // the first start; there is nothing to go back to
	folder  bool // a folder, not a server
	inputs  [fieldCount]textinput.Model
	focus   field
	cancel  context.CancelFunc // ends checking; nil when not
	seq     int                // tells its answer from an earlier one's
	msg     string
	isErr   bool
}

// checkedMsg is the result of checking what was typed.
type checkedMsg struct {
	seq int
	lib config.Library
	err error
}

// setupDone says how a key press ended the setup, if it did.
type setupDone int

const (
	setupStays setupDone = iota
	setupLeft
)

func newSetup(th theme.Theme, first bool, o Options) *setup {
	s := &setup{theme: th, first: first, servers: o.OnlyServers, reach: o.Reach}
	if s.servers {
		s.focus = fieldAddress
	}
	hints := map[field]string{fieldAddress: "https://music.example.com or nas:4533", fieldFolder: "~/Music"}
	for f := fieldAddress; f <= fieldFolder; f++ {
		in := textinput.New()
		in.Prompt, in.Placeholder, in.CharLimit, in.Width = "", hints[f], 1024, 44
		if o.Static {
			in.Cursor.SetMode(cursor.CursorStatic)
		}
		s.inputs[f] = in
	}
	s.inputs[fieldPassword].EchoMode = textinput.EchoPassword
	s.setFocus(s.focus)
	return s
}

// fields returns the fields shown, in order.
func (s *setup) fields() []field {
	if s.folder {
		return []field{fieldKind, fieldFolder, fieldAdd, fieldCancel}
	}
	if s.servers {
		return []field{fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
	}
	return []field{fieldKind, fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
}

func (s *setup) isInput(f field) bool { return f >= fieldAddress && f <= fieldFolder }

func (s *setup) setFocus(f field) {
	if s.isInput(s.focus) {
		s.inputs[s.focus].Blur()
	}
	s.focus = f
	if s.isInput(f) {
		s.inputs[f].Focus()
	}
}

func (s *setup) move(by int) {
	fs := s.fields()
	for i, f := range fs {
		if f == s.focus {
			s.setFocus(fs[(i+by+len(fs))%len(fs)])
			return
		}
	}
}

func (s *setup) say(text string, isErr bool) { s.msg, s.isErr = text, isErr }

// wrong says what is wrong with a field.
func (s *setup) wrong(f field, text string) tea.Cmd {
	s.say(text, true)
	s.setFocus(f)
	return nil
}

// check tries what was typed.
func (s *setup) check() tea.Cmd {
	var try func(context.Context) (config.Library, error)
	if s.folder {
		typed := s.inputs[fieldFolder].Value()
		if strings.TrimSpace(typed) == "" {
			return s.wrong(fieldFolder, "enter the folder with your music")
		}
		s.say("Looking for music…", false)
		try = func(ctx context.Context) (config.Library, error) {
			dir, err := local.Check(ctx, typed)
			return config.Library{Name: filepath.Base(dir), Type: config.TypeFolder, Path: dir}, err
		}
	} else {
		address, err := subsonic.CleanAddress(s.inputs[fieldAddress].Value())
		if err != nil {
			return s.wrong(fieldAddress, err.Error())
		}
		if s.reach != nil {
			if note, blocked := s.reach(address); blocked {
				return s.wrong(fieldAddress, note)
			}
		}
		user, password := strings.TrimSpace(s.inputs[fieldUser].Value()), s.inputs[fieldPassword].Value()
		if user == "" {
			return s.wrong(fieldUser, "enter your user name")
		}
		if password == "" {
			return s.wrong(fieldPassword, "enter your password")
		}
		s.say("Signing in…", false)
		try = func(ctx context.Context) (config.Library, error) {
			cred := subsonic.NewCredentials(user, password)
			lib := config.Library{Name: "Server", Type: config.TypeSubsonic, URL: address, User: user, Salt: cred.Salt, Token: cred.Token}
			c, err := subsonic.New(lib.Name, address, cred)
			if err != nil {
				return lib, err
			}
			kind, err := c.Ping(ctx)
			if kind != "" {
				lib.Name = strings.ToUpper(kind[:1]) + kind[1:]
			}
			return lib, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	s.cancel = cancel
	s.seq++
	seq := s.seq
	return func() tea.Msg {
		lib, err := try(ctx)
		return checkedMsg{seq, lib, err}
	}
}

// checked deals with the answer, and reports whether it worked.
func (s *setup) checked(m checkedMsg) bool {
	if m.seq != s.seq || s.cancel == nil {
		return false
	}
	s.stop()
	if m.err == nil {
		return true
	}
	s.say(m.err.Error(), true)
	switch {
	case errors.Is(m.err, subsonic.ErrRefused):
		s.inputs[fieldPassword].SetValue("")
		s.setFocus(fieldPassword)
	case errors.Is(m.err, context.DeadlineExceeded):
		s.say("That took too long", true)
	}
	return false
}

func (s *setup) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *setup) key(msg tea.KeyMsg) (setupDone, tea.Cmd) {
	k := msg.String()
	if s.cancel != nil {
		if k == "esc" {
			s.stop()
			s.say("Stopped", false)
		}
		return setupStays, nil
	}
	switch k {
	case "esc":
		return setupLeft, nil
	case "tab", "down":
		s.move(1)
		return setupStays, nil
	case "shift+tab", "up":
		s.move(-1)
		return setupStays, nil
	case "left", "right", " ":
		switch s.focus {
		case fieldKind:
			s.folder = !s.folder
			s.say("", false)
			return setupStays, nil
		case fieldAdd:
			s.setFocus(fieldCancel)
			return setupStays, nil
		case fieldCancel:
			s.setFocus(fieldAdd)
			return setupStays, nil
		}
	case "enter":
		switch s.focus {
		case fieldKind, fieldAddress, fieldUser:
			s.move(1)
			return setupStays, nil
		case fieldCancel:
			return setupLeft, nil
		}
		return setupStays, s.check()
	}
	return setupStays, s.input(msg)
}

// input passes a message to the focused field.
func (s *setup) input(msg tea.Msg) tea.Cmd {
	if !s.isInput(s.focus) {
		return nil
	}
	var cmd tea.Cmd
	s.inputs[s.focus], cmd = s.inputs[s.focus].Update(msg)
	return cmd
}

// expect returns what to say about the address, once it is typed.
func (s *setup) expect() string {
	if s.reach == nil || s.folder || s.focus == fieldAddress {
		return ""
	}
	note, _ := s.reach(s.inputs[fieldAddress].Value())
	return note
}

func (s *setup) view(width, height int) string {
	th := s.theme
	fg := func(c lipgloss.TerminalColor) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	picked := lipgloss.NewStyle().Foreground(th.SelectedFg).Background(th.SelectedBg)
	button := func(text string, f field) string {
		if s.focus == f {
			return picked.Render("[ " + text + " ]")
		}
		return fg(th.Fg).Render("[ " + text + " ]")
	}
	kind := func(text string, on bool) string {
		switch {
		case on && s.focus == fieldKind:
			return picked.Render("● " + text)
		case on:
			return fg(th.Accent).Render("● " + text)
		}
		return fg(th.Muted).Render("○ " + text)
	}
	const w = 58
	label := fg(th.Fg).Width(12)
	var lines []string
	add := func(l ...string) { lines = append(lines, l...) }
	add(wordmark(th), "")
	if s.first {
		add(fg(th.Muted).Render("Where is your music? You can add more places later."), "")
	} else {
		add(fg(th.Muted).Render("Add a library."), "")
	}
	hint := ""
	if s.focus == fieldKind {
		hint = fg(th.Muted).Render("   ← → to change")
	}
	if !s.servers {
		add(label.Render("Kind") + kind("Server", !s.folder) + "  " + kind("Folder", s.folder) + hint)
	}
	note := ""
	if s.folder {
		add(label.Render("Folder")+s.inputs[fieldFolder].View(), "", "")
		note = "idelia only reads the files."
	} else {
		add(label.Render("Address")+s.inputs[fieldAddress].View(),
			label.Render("User name")+s.inputs[fieldUser].View(),
			label.Render("Password")+s.inputs[fieldPassword].View())
		note = "Navidrome or another Subsonic server. The password itself isn't saved."
	}
	status := fg(th.Muted).Width(w).Render(note)
	switch {
	case s.msg != "" && s.isErr:
		status = fg(th.Error).Width(w).Render("✕ " + s.msg)
	case s.msg != "":
		status = fg(th.Muted).Width(w).Render(s.msg)
	case s.expect() != "":
		status = fg(th.Warning).Width(w).Render(s.expect())
	case !s.folder && subsonic.Exposed(s.inputs[fieldAddress].Value()):
		status = fg(th.Warning).Width(w).Render("This address has no https, so others on the way could read what is sent and use your account.")
	}
	leave := "Cancel"
	if s.first {
		leave = "Quit"
	}
	add("", lipgloss.NewStyle().Height(2).Render(status), "", button("Add", fieldAdd)+"  "+button(leave, fieldCancel))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(th.FocusBorder).Padding(0, 3).Render(strings.Join(lines, "\n"))
	return fit(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box), width, height)
}
