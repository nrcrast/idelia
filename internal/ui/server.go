package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/suggest"
)

const serverTime = 40 * time.Second // it may try a login for 20

// Sharing is what depends on whether idelia works alone or shares with other
// devices.
type Sharing struct {
	// Server is what it shares through, and Shared what is shared; nil alone.
	Server *api.Client
	Shared *Shared
	Save   func(config.Config) error
	// Discover makes the lists of new music; nil if that isn't possible.
	Discover func(context.Context, Question) (suggest.Lists, error)
	// Reactions are what the user said about them.
	Reactions     suggest.Reactions
	SaveReactions func(suggest.Reactions) error
	// Stations are those on Home, and SaveStations keeps them.
	Stations     []music.Station
	SaveStations func([]music.Station) error
	// HandOver gives a message to a command, unless it had the same before.
	HandOver func(ctx context.Context, command []string, m suggest.Message) error
}

type (
	// pairedMsg is the result of pairing with a server.
	pairedMsg struct {
		server config.Server
		note   string           // what it couldn't take over
		libs   []config.Library // in a page, those of the server
		err    error
	}
	// serverMsg is what the server said about itself.
	serverMsg struct {
		from    *api.Client
		setup   api.Setup
		devices []api.Device
		err     error
	}
	// toldMsg is the result of telling the server something.
	toldMsg struct {
		from *api.Client
		text string
		err  error
	}
	// leftMsg comes when the server couldn't be told that this device left.
	leftMsg struct{ done string }
	// codeMsg is a code for another device.
	codeMsg struct {
		from *api.Client
		code api.Code
		err  error
	}
)

func (a *App) serverRow() setting {
	x := setting{name: "idelia server", value: "Not connected", help: "An idelia server shares wishes, stations and suggestions between your devices. Press Enter to connect."}
	switch {
	case a.o.Pair == nil:
		x.value, x.help = "Not available here", ""
	case a.o.Server != nil:
		x.value, x.help = a.o.Server.Address(), "Press Enter to pair devices and plugins, and to see what has access."
	}
	return x
}

// openServer shows what there is to do with the server, or asks for one.
func (a *App) openServer() tea.Cmd {
	c := a.o.Server
	switch {
	case a.o.Pair == nil:
		return nil
	case c == nil:
		return a.askServer("")
	}
	return tea.Batch(a.say(askingServer, false), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), serverTime)
		defer cancel()
		m := serverMsg{from: c}
		if m.setup, m.err = c.Setup(ctx); m.err == nil {
			m.devices, m.err = c.Devices(ctx)
		}
		return m
	})
}

func (a *App) askServer(address string) tea.Cmd {
	cmd := a.askName("idelia server", address, func(address string) tea.Cmd {
		base, err := subsonic.CleanAddress(address)
		if err != nil {
			return tea.Batch(a.askServer(address), a.say(capital(err.Error()), true))
		}
		return a.askCode(base)
	})
	a.prompt.label = "Address: "
	a.prompt.note = func(typed string) (string, bool) {
		if a.o.Reach != nil {
			if note, blocked := a.o.Reach(typed); note != "" {
				return note, !blocked
			}
		}
		if subsonic.Exposed(typed) {
			return "This address has no https. Others on the network could read what idelia sends.", true
		}
		return "An idelia server shares wishes, stations and suggestions between your devices.", true
	}
	return cmd
}

func (a *App) askCode(address string) tea.Cmd {
	cmd := a.askName("idelia server at "+address, "", func(code string) tea.Cmd {
		c, pair, page := a.o.Config, a.o.Pair, a.o.Page != nil
		return tea.Batch(a.say("Pairing…", false), func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 2*serverTime)
			defer cancel()
			s, err := pair(ctx, address, code)
			if err != nil {
				return pairedMsg{err: err}
			}
			m := pairedMsg{server: s, note: introduce(ctx, s, c)}
			if page {
				m.libs, m.err = libraries(ctx, s)
			}
			return m
		})
	})
	a.prompt.label = "Code: "
	a.prompt.note = func(string) (string, bool) {
		return "To get a code, run “idelia pair” on the server, or open the settings on a paired device. A new server also gets the login of your music server and your ListenBrainz name.", true
	}
	return cmd
}

// introduce tells a new server where the music is. It returns what didn't work.
func introduce(ctx context.Context, s config.Server, c config.Config) string {
	x, err := api.At(s.URL, s.Key)
	if err != nil {
		return err.Error()
	}
	has, err := x.Setup(ctx)
	if err != nil {
		return err.Error()
	}
	if has.ListenBrainz == "" && c.ListenBrainz != "" {
		if err := x.SetUser(ctx, c.ListenBrainz); err != nil {
			return err.Error()
		}
	}
	if len(has.Libraries) > 0 {
		return ""
	}
	sent := false
	for _, l := range c.Libraries {
		if l.Type != config.TypeSubsonic {
			continue
		}
		if err := x.SetLibrary(ctx, api.Of(l)); err != nil {
			return err.Error()
		}
		sent = true
	}
	if !sent && slices.ContainsFunc(c.Libraries, func(l config.Library) bool { return l.Type == config.TypePlex }) {
		return "the idelia server has to sign in to Plex itself"
	}
	return ""
}

func (a *App) paired(m pairedMsg) tea.Cmd {
	if m.err != nil {
		return a.say("Not paired: "+m.err.Error(), true)
	}
	c := a.o.Config
	c.Server = m.server
	if a.o.Page != nil {
		c.Libraries, c.View = m.libs, ""
	}
	cmd, ok := a.shareAs(c)
	if !ok {
		return cmd
	}
	if a.o.Page != nil {
		cmd = tea.Batch(cmd, a.relibrary())
	}
	switch {
	case m.note != "":
		return tea.Batch(cmd, a.say("Paired, but "+m.note+". Open “idelia server” in the settings to correct it", true))
	}
	return tea.Batch(cmd, a.say("Paired. Your devices now share wishes, stations and suggestions", false))
}

// shareAs changes over to working alone, or with another server.
func (a *App) shareAs(c config.Config) (tea.Cmd, bool) {
	s, err := a.o.Share(c)
	if err == nil {
		err = s.Save(c)
	}
	if err != nil {
		return a.say("The settings can't be saved: "+err.Error(), true), false
	}
	a.o.Sharing, a.o.Config = s, c
	a.syncing, a.disc.before = syncing{seq: a.syncing.seq + 1}, nil
	a.showNew()
	a.showHome()
	return tea.Batch(a.syncNow(false), a.discover(false)), true
}

// gotServer shows the menu of the server.
func (a *App) gotServer(m serverMsg) tea.Cmd {
	a.answered()
	if m.from != a.o.Server || a.settings == nil || a.covered() {
		return nil // the user has gone on
	}
	items := []menuItem{}
	if m.err != nil {
		if errors.Is(m.err, api.ErrKey) {
			items = append(items, menuItem{label: "Pair this device again", part: m.from.Address(), run: func() tea.Cmd { return a.askCode(m.from.Address()) }})
		} else {
			items = append(items, menuItem{label: "Try again", part: m.err.Error(), run: a.openServer})
		}
	} else {
		items = append(items, menuItem{label: "Pair another device", part: "shows a code for it", run: func() tea.Cmd {
			return a.askNewCode(m.from, api.For{})
		}}, menuItem{label: "Pair a plugin", part: "shows a code for it", run: func() tea.Cmd {
			return a.askNewCode(m.from, api.For{Plugin: true})
		}})
		items = append(items, a.serverSetup(m)...)
		for _, d := range m.devices {
			part := "seen " + d.Seen.Local().Format("2 January 15:04")
			if d.You {
				part = "this one"
			}
			label := "Device "
			if len(d.May) > 0 {
				label, part = "Plugin ", part+", "+mays(d.May)
			}
			items = append(items, menuItem{label: label + music.Printable(d.Name), part: part, run: func() tea.Cmd { return a.askRemove(m, d) }})
		}
	}
	leave := menuItem{label: "Stop using the server", part: "this device keeps its copy", run: func() tea.Cmd { return a.askLeave(m) }}
	if p := a.o.Page; p != nil {
		leave.label, leave.part = "Sign out", "removes this browser's access"
		items = append(items, menuItem{label: "Stay signed in", part: map[bool]string{true: "yes", false: "no, only until this tab is closed"}[p.Stays()], run: func() tea.Cmd { return a.stay(!p.Stays()) }})
	}
	items = append(items, leave)
	a.choose("idelia server", items, nil)
	return nil
}

// mays says what a plugin can do.
func mays(may []string) string {
	var out []string
	for _, x := range may {
		switch x {
		case api.MayWanted:
			out = append(out, "can see what you want and report on it")
		default: // of a newer server
			out = append(out, "can do “"+music.Printable(x)+"”")
		}
	}
	return strings.Join(out, ", ")
}

// serverSetup returns the rows for what the server works with.
func (a *App) serverSetup(m serverMsg) (items []menuItem) {
	mine := func(name string) (config.Library, bool) {
		i := slices.IndexFunc(a.o.Config.Libraries, func(l config.Library) bool { return l.Type == config.TypeSubsonic && l.Name == name && !a.through(l) })
		if i < 0 {
			return config.Library{}, false
		}
		return a.o.Config.Libraries[i], true
	}
	has, plex := map[string]bool{}, false
	for _, l := range m.setup.Libraries {
		has[l.Name] = true
		if l.Kind == api.KindPlex {
			plex = true
			items = append(items, menuItem{label: "Uses " + music.Printable(l.Name), part: "on Plex; press Enter to sign in again", run: func() tea.Cmd { return a.askPlex(m.from) }})
			continue
		}
		items = append(items, menuItem{label: "Uses " + music.Printable(l.Name), part: music.Printable(l.URL), run: func() tea.Cmd {
			own, ok := mine(l.Name)
			if !ok {
				return a.say("Another device added "+l.Name+". Change it on that device", false)
			}
			return a.askAddress(own)
		}})
	}
	for _, l := range a.o.Config.Libraries {
		if l.Type == config.TypeSubsonic && !has[l.Name] && !a.through(l) {
			items = append(items, menuItem{label: "Let it use " + l.Name, part: "sends the login for " + l.URL, run: func() tea.Cmd { return a.askAddress(l) }})
		}
	}
	if !plex {
		items = append(items, menuItem{label: "Let it use Plex", part: "shows a code to sign in", run: func() tea.Cmd { return a.askPlex(m.from) }})
	}
	name := m.setup.ListenBrainz
	if name == "" {
		name = "none; suggestions need one"
	}
	return append(items, menuItem{label: "ListenBrainz user name", part: music.Printable(name), run: a.askUser})
}

// askPlex lets the server into Plex. In a page, that library shows up here, too.
func (a *App) askPlex(c *api.Client) tea.Cmd {
	s := newSetup(a.theme, false, a.o)
	s.plexNew, s.plex, s.only = func() PlexSignIn { return serverPlex{c} }, true, a.o.Page == nil
	s.setFocus(fieldAdd)
	a.setup = s
	return nil
}

// askAddress asks where the server finds a library. It suggests the address
// that this device uses. The server's may be from another device, and a login
// mustn't go there without the user having typed it.
func (a *App) askAddress(l config.Library) tea.Cmd {
	cmd := a.askName(l.Name+" · for the idelia server", l.URL, func(address string) tea.Cmd {
		x := api.Of(l)
		x.URL = address
		c := a.o.Server
		return a.tell("The idelia server uses "+l.Name, func(ctx context.Context) error { return c.SetLibrary(ctx, x) })
	})
	a.prompt.label = "Address: "
	a.prompt.note = func(string) (string, bool) {
		return "Type the address that the idelia server uses. In a container, localhost is the container itself. idelia also sends the login for this library.", true
	}
	return cmd
}

func (a *App) askRemove(m serverMsg, d api.Device) tea.Cmd {
	if d.You {
		return a.askLeave(m)
	}
	name, kind := music.Printable(d.Name), "Device "
	if len(d.May) > 0 {
		kind = "Plugin "
	}
	a.choose(kind+name, []menuItem{
		{label: "Keep it", run: func() tea.Cmd { return a.gotServer(m) }},
		{label: "Remove its access", part: "it keeps its own copy", run: func() tea.Cmd {
			return a.tell(name+" has no access any more", func(ctx context.Context) error { return m.from.Remove(ctx, d.ID) })
		}},
	}, nil)
	return nil
}

func (a *App) askLeave(m serverMsg) tea.Cmd {
	title, keep, stop, part, done := "Stop using the idelia server?", "Keep using it", "Stop", "this device keeps your wishlist and stations", "This device works alone now"
	if a.o.Page != nil {
		title, keep, stop, part, done = "Sign out of the idelia server?", "Stay", "Sign out", "you can sign in again later", "Signed out"
	}
	a.choose(title, []menuItem{
		{label: keep, run: func() tea.Cmd { return a.gotServer(m) }},
		{label: stop, part: part, run: func() tea.Cmd {
			c := a.o.Config
			c.Server = config.Server{}
			c.Libraries = slices.DeleteFunc(slices.Clone(c.Libraries), a.through)
			if a.o.Page != nil { // they are of the user's other devices, too
				c.ListenBrainz, c.Suggestions = "", config.Suggestions{}
			}
			cmd, ok := a.shareAs(c)
			if !ok {
				return cmd
			}
			if a.o.Page != nil {
				cmd = tea.Batch(cmd, a.relibrary())
			}
			return tea.Batch(cmd, a.say(done, false), func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), serverTime)
				defer cancel()
				if err := m.from.Remove(ctx, "self"); err != nil && !errors.Is(err, api.ErrKey) {
					return leftMsg{done}
				}
				return nil
			})
		}},
	}, nil)
	return nil
}

// tell does something on the server, and says so.
func (a *App) tell(text string, do func(context.Context) error) tea.Cmd {
	c := a.o.Server
	return tea.Batch(a.say(askingServer, false), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), serverTime)
		defer cancel()
		return toldMsg{c, text, do(ctx)}
	})
}

func (a *App) askNewCode(c *api.Client, what api.For) tea.Cmd {
	return tea.Batch(a.say(askingServer, false), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), serverTime)
		defer cancel()
		code, err := c.NewCode(ctx, what)
		return codeMsg{c, code, err}
	})
}

const askingServer = "Asking the idelia server…"

// answered takes away that the server is being asked, once it has answered.
func (a *App) answered() {
	if a.notice == askingServer {
		a.notice = ""
	}
}

func (a *App) gotCode(m codeMsg) tea.Cmd {
	a.answered()
	switch {
	case m.from != a.o.Server || a.covered():
	case m.err != nil:
		return a.say("That didn't work: "+m.err.Error(), true)
	default:
		title := "Code for another device"
		if m.code.Plugin {
			title = "Code for a plugin"
		}
		a.choose(title, []menuItem{{label: m.code.Code, part: "works once, until " + m.code.Until.Local().Format("15:04"), run: func() tea.Cmd { return nil }}}, nil)
	}
	return nil
}

func (a *App) told(m toldMsg) tea.Cmd {
	switch {
	case m.from != a.o.Server:
		return nil
	case m.err != nil:
		return a.say("That didn't work: "+m.err.Error(), true)
	}
	return tea.Batch(a.say(m.text, false), a.syncLater())
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
