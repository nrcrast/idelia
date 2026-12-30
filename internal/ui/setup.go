package ui

import (
	"cmp"
	"context"
	"errors"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/local"
	"github.com/nrcrast/idelia/internal/server/api"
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
	fieldCode
	fieldStay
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
	// In a page, there is another choice than a music server: device pairs with
	// an idelia server. If it has one already, via, that one gets the login.
	page   bool
	device bool
	stay   bool // signed in, after the tab is closed
	pair   func(ctx context.Context, address, code string) (config.Server, error)
	via    *api.Client
	free   func(string) string // a name that no library has
	inputs [fieldCount]textinput.Model
	focus  field
	cancel context.CancelFunc // ends checking; nil when not
	seq    int                // tells its answer from an earlier one's
	msg    string
	isErr  bool
}

// checkedMsg is the result of checking what was typed.
type checkedMsg struct {
	seq int
	lib config.Library
	err error
	// Or, after pairing:
	server config.Server
	libs   []config.Library
}

// setupDone says how a key press ended the setup, if it did.
type setupDone int

const (
	setupStays setupDone = iota
	setupLeft
)

func newSetup(th theme.Theme, first bool, o Options) *setup {
	s := &setup{theme: th, first: first, servers: o.OnlyServers, reach: o.Reach, free: o.Config.FreeName}
	if s.servers {
		s.focus = fieldAddress
	}
	if o.Page != nil && o.Server != nil {
		s.via, s.reach = o.Server, nil // the browser doesn't go there
	}
	s.page, s.pair = first && o.Page != nil && o.Server == nil && o.Pair != nil, o.Pair
	s.stay = s.page && o.Page.Stays()
	hints := map[field]string{fieldAddress: "https://music.example.com or nas:4533", fieldFolder: "~/Music", fieldCode: "ABCD-EFGH"}
	for f := fieldAddress; f <= fieldCode; f++ {
		in := newField(1024, 44, o.Static)
		in.Placeholder = hints[f]
		s.inputs[f] = in
	}
	s.inputs[fieldPassword].EchoMode = textinput.EchoPassword
	if at := cmp.Or(o.Config.Server.URL, address(o.Page)); s.page && at != "" {
		s.device, s.focus = true, fieldCode
		s.inputs[fieldAddress].SetValue(at)
	}
	s.setFocus(s.focus)
	return s
}

func address(p *Page) string {
	if p == nil {
		return ""
	}
	return p.Server
}

// fields returns the fields shown, in order.
func (s *setup) fields() []field {
	if s.folder {
		return []field{fieldKind, fieldFolder, fieldAdd, fieldCancel}
	}
	if s.device {
		return []field{fieldKind, fieldAddress, fieldCode, fieldStay, fieldAdd, fieldCancel}
	}
	if s.servers && !s.page {
		return []field{fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
	}
	if s.page {
		return []field{fieldKind, fieldAddress, fieldUser, fieldPassword, fieldStay, fieldAdd, fieldCancel}
	}
	return []field{fieldKind, fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
}

func (s *setup) isInput(f field) bool { return f >= fieldAddress && f <= fieldCode }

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
	if s.device {
		return s.checkCode()
	}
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
		via, free := s.via, s.free
		try = func(ctx context.Context) (config.Library, error) {
			if via != nil {
				cred := subsonic.NewCredentials(user, password)
				l := api.Library{Name: free("Navidrome"), URL: address, User: user, Salt: cred.Salt, Token: cred.Token}
				if err := via.SetLibrary(ctx, l); err != nil {
					return config.Library{}, err
				}
				return Through(config.Server{URL: via.Address(), Key: via.Key()}, []api.Library{l})[0], nil
			}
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
	return s.trying(func(ctx context.Context) (m checkedMsg) { m.lib, m.err = try(ctx); return m })
}

func (s *setup) trying(try func(context.Context) checkedMsg) tea.Cmd {
	limit := 20 * time.Second
	if s.via != nil {
		limit = serverTime // the server tries for so long
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	s.cancel = cancel
	s.seq++
	seq := s.seq
	return func() tea.Msg {
		m := try(ctx)
		m.seq = seq
		return m
	}
}

// checkCode pairs with an idelia server.
func (s *setup) checkCode() tea.Cmd {
	at, err := subsonic.CleanAddress(s.inputs[fieldAddress].Value())
	if err != nil {
		return s.wrong(fieldAddress, err.Error())
	}
	if s.reach != nil {
		if note, blocked := s.reach(at); blocked {
			return s.wrong(fieldAddress, note)
		}
	}
	code := strings.TrimSpace(s.inputs[fieldCode].Value())
	if code == "" {
		return s.wrong(fieldCode, "enter the code")
	}
	s.say("Pairing…", false)
	pair := s.pair
	return s.trying(func(ctx context.Context) (m checkedMsg) {
		if m.server, m.err = pair(ctx, at, code); m.err == nil {
			m.libs, m.err = libraries(ctx, m.server)
		}
		return m
	})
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

func (s *setup) key(msg tea.KeyPressMsg) (setupDone, tea.Cmd) {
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
	case "left", "right", "space":
		switch s.focus {
		case fieldKind:
			if s.page {
				s.device = !s.device
			} else {
				s.folder = !s.folder
			}
			s.say("", false)
			return setupStays, nil
		case fieldStay:
			s.stay = !s.stay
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

// input passes a message to the focused field. Nothing is pasted while what
// was typed is tried.
func (s *setup) input(msg tea.Msg) tea.Cmd {
	if _, pasted := msg.(tea.PasteMsg); !s.isInput(s.focus) || pasted && s.cancel != nil {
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
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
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
	if s.page {
		add(label.Render("Kind") + kind("Music server", !s.device) + "  " + kind("idelia server", s.device) + hint)
	} else if !s.servers {
		add(label.Render("Kind") + kind("Server", !s.folder) + "  " + kind("Folder", s.folder) + hint)
	}
	note := ""
	if s.device {
		add(label.Render("Address")+s.inputs[fieldAddress].View(), label.Render("Code")+s.inputs[fieldCode].View(), "")
		note = "A paired device shows a code in its settings, and so does “idelia pair” on the server."
	} else if s.folder {
		add(label.Render("Folder")+s.inputs[fieldFolder].View(), "", "")
		note = "idelia only reads the files."
	} else {
		add(label.Render("Address")+s.inputs[fieldAddress].View(),
			label.Render("User name")+s.inputs[fieldUser].View(),
			label.Render("Password")+s.inputs[fieldPassword].View())
		note = "Navidrome or another Subsonic server. The password itself isn't saved."
		if s.via != nil {
			note = "Navidrome or another Subsonic server, at the address where the idelia server finds it. Only that gets the login."
		}
	}
	if s.page {
		text := "○ Stay signed in"
		if s.stay {
			text = "● Stay signed in"
		}
		style, hint := fg(th.Fg), "   or only until this tab is closed"
		if s.focus == fieldStay {
			style, hint = picked, "   Space to change"
		}
		add(label.Render("") + style.Render(text) + fg(th.Muted).Render(hint))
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
