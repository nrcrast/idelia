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
	fieldWith
	fieldUser
	fieldPassword
	fieldFolder
	fieldCode
	fieldStay
	fieldPlace // one of several with music on Plex
	fieldAdd
	fieldCancel
	fieldDocs // opens the documentation
	fieldCount
)

// setup asks for a library: on the first start, and to add another one.
type setup struct {
	theme theme.Theme
	// servers leaves folders out, and reach says what to expect of an address
	// (see Options).
	servers bool
	reach   func(string) (string, bool)
	first   bool               // the first start; there is nothing to go back to
	open    func(string) error // shows a page in the browser; may be nil
	folder  bool               // a folder, not a server
	plex    bool               // Plex, not another server
	plexNew func() PlexSignIn  // nil if Plex can't be used here
	only    bool               // Plex, and only for the idelia server
	px      plexSetup
	// In a page, there is another choice than a music server: device pairs with
	// an idelia server. If it has one already, via, that one gets the login.
	page   bool
	device bool
	login  bool // with the music server's login, not with a code
	signIn func(ctx context.Context, address, user, password string) (config.Server, error)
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
	s := &setup{theme: th, first: first, servers: o.OnlyServers, reach: o.Reach, open: o.OpenLink, free: o.Config.FreeName, plexNew: o.Plex}
	if s.servers {
		s.focus = fieldAddress
	}
	if o.Page != nil && o.Server != nil {
		s.via, s.reach = o.Server, nil // the browser doesn't go there
		s.plexNew = func() PlexSignIn { return serverPlex{o.Server} }
	}
	s.page, s.pair = first && o.Page != nil && o.Server == nil && o.Pair != nil, o.Pair
	if s.stay = s.page && o.Page.Stays(); s.page {
		s.login, s.signIn = !o.Page.OnlyCodes, o.Page.SignIn
	}
	hints := map[field]string{fieldAddress: "https://music.example.com or nas:4533", fieldFolder: "~/Music", fieldCode: "ABCD-EFGH"}
	for f := fieldAddress; f <= fieldCode; f++ {
		in := newField(1024, 44, o.Static)
		in.Placeholder = hints[f]
		s.inputs[f] = in
	}
	s.inputs[fieldPassword].EchoMode = textinput.EchoPassword
	if at := cmp.Or(o.Config.Server.URL, address(o.Page)); s.page && at != "" {
		s.device, s.focus = true, fieldUser
		if !s.login {
			s.focus = fieldCode
		}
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
	if s.first {
		return append(s.asked(), fieldDocs)
	}
	return s.asked()
}

func (s *setup) asked() []field {
	if s.plex {
		return s.plexFields()
	}
	if s.folder {
		return []field{fieldKind, fieldFolder, fieldAdd, fieldCancel}
	}
	if s.device && s.login {
		return []field{fieldKind, fieldAddress, fieldWith, fieldUser, fieldPassword, fieldStay, fieldAdd, fieldCancel}
	}
	if s.device {
		return []field{fieldKind, fieldAddress, fieldWith, fieldCode, fieldStay, fieldAdd, fieldCancel}
	}
	if s.servers && !s.page && s.plexNew == nil {
		return []field{fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
	}
	if s.page {
		return []field{fieldKind, fieldAddress, fieldUser, fieldPassword, fieldStay, fieldAdd, fieldCancel}
	}
	return []field{fieldKind, fieldAddress, fieldUser, fieldPassword, fieldAdd, fieldCancel}
}

func (s *setup) isInput(f field) bool { return f >= fieldAddress && f <= fieldCode && f != fieldWith }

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

// turn goes to the next kind of library, or to the one before.
func (s *setup) turn(back bool) {
	kinds := 3 // server, Plex, folder
	at, by := 0, 1
	switch {
	case s.plex:
		at = 1
	case s.folder:
		at = 2
	}
	if back {
		by = -1
	}
	for range kinds {
		if at = (at + by + kinds) % kinds; at == 0 || at == 1 && s.plexNew != nil || at == 2 && !s.servers {
			break
		}
	}
	s.plex, s.folder, s.px = at == 1, at == 2, plexSetup{}
}

func (s *setup) plexKind(kind func(string, bool) string) string {
	if s.plexNew == nil {
		return ""
	}
	return "  " + kind("Plex", s.plex)
}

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
		return s.checkDevice()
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
		user, password, cmd, ok := s.typedLogin()
		if !ok {
			return cmd
		}
		s.say("Signing in…", false)
		via, free := s.via, s.free
		try = func(ctx context.Context) (config.Library, error) {
			if via != nil {
				cred := subsonic.NewCredentials(user, password)
				l := api.Library{Name: free("Server"), URL: address, User: user, Salt: cred.Salt, Token: cred.Token}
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

// typedLogin returns the user name and password, or says what is missing.
func (s *setup) typedLogin() (user, password string, cmd tea.Cmd, ok bool) {
	user, password = strings.TrimSpace(s.inputs[fieldUser].Value()), s.inputs[fieldPassword].Value()
	if user == "" {
		return "", "", s.wrong(fieldUser, "enter your user name"), false
	}
	if password == "" {
		return "", "", s.wrong(fieldPassword, "enter your password"), false
	}
	return user, password, nil, true
}

// checkDevice signs in to an idelia server, or pairs with it.
func (s *setup) checkDevice() tea.Cmd {
	at, err := subsonic.CleanAddress(s.inputs[fieldAddress].Value())
	if err != nil {
		return s.wrong(fieldAddress, err.Error())
	}
	if s.reach != nil {
		if note, blocked := s.reach(at); blocked {
			return s.wrong(fieldAddress, note)
		}
	}
	var join func(context.Context) (config.Server, error)
	if s.login {
		user, password, cmd, ok := s.typedLogin()
		if !ok {
			return cmd
		}
		s.say("Signing in…", false)
		signIn := s.signIn
		join = func(ctx context.Context) (config.Server, error) { return signIn(ctx, at, user, password) }
	} else {
		code := strings.TrimSpace(s.inputs[fieldCode].Value())
		if code == "" {
			return s.wrong(fieldCode, "enter the code")
		}
		s.say("Pairing…", false)
		pair := s.pair
		join = func(ctx context.Context) (config.Server, error) { return pair(ctx, at, code) }
	}
	return s.trying(func(ctx context.Context) (m checkedMsg) {
		if m.server, m.err = join(ctx); m.err == nil {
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
	if s.plex {
		if cmd, handled := s.plexKey(k); handled {
			return setupStays, cmd
		}
	}
	if s.cancel != nil && !(s.plex && s.px.step == plexCode) {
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
				s.turn(k == "left")
			}
			s.say("", false)
			return setupStays, nil
		case fieldWith:
			s.login = !s.login
			s.say("", false)
			return setupStays, nil
		case fieldStay:
			s.stay = !s.stay
			return setupStays, nil
		case fieldAdd:
			s.setFocus(fieldCancel)
			if k == "left" && s.first {
				s.setFocus(fieldDocs)
			}
			return setupStays, nil
		case fieldCancel:
			s.setFocus(fieldAdd)
			if k != "left" && s.first {
				s.setFocus(fieldDocs)
			}
			return setupStays, nil
		case fieldDocs:
			s.setFocus(fieldAdd)
			if k == "left" {
				s.setFocus(fieldCancel)
			}
			return setupStays, nil
		}
	case "enter":
		switch s.focus {
		case fieldKind, fieldAddress, fieldWith, fieldUser:
			s.move(1)
			return setupStays, nil
		case fieldCancel:
			return setupLeft, nil
		case fieldDocs:
			part := docsStart
			if s.device {
				part = docsBrowser
			}
			return setupStays, openDocs(part, s.open)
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
	pick := func(f field, text string, on bool) string {
		switch {
		case on && s.focus == f:
			return picked.Render("● " + text)
		case on:
			return fg(th.Accent).Render("● " + text)
		}
		return fg(th.Muted).Render("○ " + text)
	}
	kind := func(text string, on bool) string { return pick(fieldKind, text, on) }
	const w = 58
	label := fg(th.Fg).Width(14)
	var lines []string
	add := func(l ...string) { lines = append(lines, l...) }
	done, leave := "Add", "Cancel"
	add(wordmark(th), "")
	if s.first {
		add(fg(th.Muted).Render("Where is your music? You can add more libraries later."), "")
	} else if s.only {
		add(fg(th.Muted).Render("Let the idelia server play from Plex."), "", "")
	} else {
		add(fg(th.Muted).Render("Add a library."), "")
	}
	hint := ""
	if s.focus == fieldKind {
		hint = fg(th.Muted).Render("   ← → to change")
	}
	if s.page {
		add(label.Render("Kind") + kind("Music server", !s.device) + "  " + kind("idelia server", s.device) + hint)
	} else if !s.only && (!s.servers || s.plexNew != nil) {
		kinds := kind("Server", !s.folder && !s.plex) + s.plexKind(kind)
		if !s.servers {
			kinds += "  " + kind("Folder", s.folder)
		}
		add(label.Render("Kind") + kinds + hint)
	}
	note := ""
	if s.plex {
		var ls []string
		ls, note, done = s.plexView(func(t string) string { return label.Render(t) }, func(t string, on bool) string { return pick(fieldPlace, t, on) },
			func(t string) string { return fg(th.Accent).Bold(true).Render(t) })
		add(ls...)
	} else if s.device {
		hint := ""
		if s.focus == fieldWith {
			hint = fg(th.Muted).Render("   ← → to change")
		}
		add(label.Render("Address")+s.inputs[fieldAddress].View(),
			label.Render("Sign in with")+pick(fieldWith, "Music server login", s.login)+"  "+pick(fieldWith, "Code", !s.login)+hint)
		if s.login {
			add(label.Render("User name")+s.inputs[fieldUser].View(), label.Render("Password")+s.inputs[fieldPassword].View())
			note = "Use the login of your music server. This browser doesn't keep the password."
		} else {
			add(label.Render("Code")+s.inputs[fieldCode].View(), "")
			note = "To get a code, open the settings on a paired device, or run “idelia pair” on the server."
		}
	} else if s.folder {
		add(label.Render("Folder")+s.inputs[fieldFolder].View(), "", "")
		note = "idelia only reads the files."
	} else {
		add(label.Render("Address")+s.inputs[fieldAddress].View(),
			label.Render("User name")+s.inputs[fieldUser].View(),
			label.Render("Password")+s.inputs[fieldPassword].View())
		note = "Any server with the Subsonic API, such as Navidrome. idelia doesn't save the password."
		if s.via != nil {
			note = "Any server with the Subsonic API. Type the address that the idelia server uses. Only the idelia server gets the login."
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
	case !s.folder && !(s.plex && s.px.step != plexAddress) && subsonic.Exposed(s.inputs[fieldAddress].Value()):
		status = fg(th.Warning).Width(w).Render("This address has no https. Others on the network could read your login and use your account.")
	}
	if s.device && s.login {
		done = "Sign in"
	}
	if s.first {
		leave = "Quit"
	}
	if s.plex && s.px.step != plexStart {
		leave = "Back"
	}
	buttons := button(done, fieldAdd) + "  " + button(leave, fieldCancel)
	if s.first {
		buttons += "  " + fg(th.Muted).Render("Help: ") + button(docsAt, fieldDocs)
	}
	add("", lipgloss.NewStyle().Height(2).Render(status), "", buttons)
	frame := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(th.FocusBorder).Padding(0, 3)
	box := frame.Render(strings.Join(lines, "\n"))
	if s.first && lipgloss.Height(box)+len(horn)+1 <= height { // the form comes first
		box = frame.Render(logo(th) + "\n\n" + strings.Join(lines, "\n"))
	}
	return fit(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box), width, height)
}
