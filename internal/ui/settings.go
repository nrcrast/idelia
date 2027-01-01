package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// preferences are the choices for albums that several libraries have.
var preferences = []struct {
	is         music.Prefer
	name, note string
}{
	{music.PreferLossless, "Lossless", "If several libraries have an album, the lossless copy plays. If the copies are equal, the one on this computer plays."},
	{music.PreferLocal, "This computer", "If several libraries have an album, the copy on this computer plays."},
	{music.PreferServer, "Server", "If several libraries have an album, the copy on the server plays."},
}

// shortest are the choices for tracks to leave out when everything is
// shuffled.
var shortest = []struct {
	seconds int
	name    string
}{{0, "Off"}, {30, "Under 30 seconds"}, {60, "Under 1 minute"}, {120, "Under 2 minutes"}}

// amounts are the choices for how many tracks come ahead, and at a time.
var amounts = []int{10, 25, 50, 100}

// nextAmount returns the choice after n, or the one before it. A value from
// the file that isn't a choice counts as the next one.
func nextAmount(n, by int) int {
	i := slices.IndexFunc(amounts, func(x int) bool { return x >= n })
	if i < 0 {
		i = len(amounts) - 1
	}
	return amounts[(i+by+len(amounts))%len(amounts)]
}

// changeMix saves a change to the music without an end, and uses it for what
// plays now.
func (a *App) changeMix(c config.Config) tea.Cmd {
	ok, cmd := a.save(c)
	if !ok {
		return cmd
	}
	a.mixAt = -1 // look again
	return tea.Batch(cmd, a.moreMix(a.player.State()))
}

// gains are the choices for evening out loudness.
var gains = []struct {
	is         player.GainMode
	name, note string
}{
	{player.GainOff, "Off", "Tracks play as loud as they are in their files."},
	{player.GainAuto, "Automatic", "An album plays by album. A shuffle or a mixed playlist plays by track. This uses the ReplayGain values in your files."},
	{player.GainTrack, "By track", "All tracks are equally loud. This uses the ReplayGain values in your files."},
	{player.GainAlbum, "By album", "All albums are equally loud, and their quiet tracks stay quiet. This uses the ReplayGain values in your files."},
}

const maxBoost = 12 // decibels

// The rows of the settings screen. Adding a library comes after the last one.
const (
	rowPrefer = iota
	rowGain
	rowBoost
	rowShortest
	rowAhead
	rowBatch
	rowCovers
	rowTheme
	rowTabs
	rowServer
	rowLibraries
)

// settings is the settings screen.
type settings struct {
	row    int
	remove string // the library to remove when x is pressed again
}

func (a *App) prefer() music.Prefer { return music.Prefer(a.o.Config.PreferCopy).Valid() }

func (a *App) gain() player.Gain {
	g := player.Gain{Mode: player.GainMode(a.o.Config.ReplayGain), Boost: min(max(a.o.Config.ReplayGainBoost, -maxBoost), maxBoost)}
	for _, x := range gains {
		if x.is == g.Mode {
			return g
		}
	}
	g.Mode = player.GainOff
	return g
}

func (a *App) changeGain(by int) tea.Cmd {
	at := 0
	for i, x := range gains {
		if x.is == a.gain().Mode {
			at = i
		}
	}
	c := a.o.Config
	c.ReplayGain = string(gains[(at+by)%len(gains)].is)
	return a.saveGain(c)
}

func (a *App) changeBoost(by int) tea.Cmd {
	c := a.o.Config
	c.ReplayGainBoost = min(max(a.gain().Boost+by, -maxBoost), maxBoost)
	return a.saveGain(c)
}

func (a *App) saveGain(c config.Config) tea.Cmd {
	ok, cmd := a.save(c)
	if ok {
		a.player.SetGain(a.gain())
	}
	return cmd
}

// boostName says how much louder everything is.
func (a *App) boostName() string {
	if n := a.gain().Boost; n != 0 {
		return fmt.Sprintf("%+d dB", n)
	}
	return "0 dB"
}

// shortest is how long a track has to be when everything is shuffled.
func (a *App) shortest() time.Duration {
	if s := a.o.Config.ShuffleShortest; s != nil {
		return time.Duration(max(*s, 0)) * time.Second
	}
	return time.Minute
}

func (a *App) changeShortest(by int) tea.Cmd {
	// A value from the file that isn't a choice counts as the next one.
	i := slices.IndexFunc(shortest, func(x struct {
		seconds int
		name    string
	}) bool {
		return time.Duration(x.seconds)*time.Second >= a.shortest()
	})
	c := a.o.Config
	c.ShuffleShortest = &shortest[(max(i, 0)+by)%len(shortest)].seconds
	_, cmd := a.save(c)
	return cmd
}

func (a *App) shortestName() string {
	for _, x := range shortest {
		if time.Duration(x.seconds)*time.Second == a.shortest() {
			return x.name
		}
	}
	return "Under " + clock(a.shortest())
}

// save keeps a changed config, or says why it can't.
func (a *App) save(c config.Config) (bool, tea.Cmd) {
	if err := a.o.Save(c); err != nil {
		return false, a.say("The settings can't be saved: "+err.Error(), true)
	}
	a.o.Config = c
	return true, nil
}

func (a *App) settingsKey(k string) tea.Cmd {
	s := a.settings
	last := len(a.shelves) + rowLibraries
	remove := s.remove
	s.remove = ""
	switch k {
	case "esc", "s", "q":
		a.settings = nil
	case "up", "k":
		s.row = max(s.row-1, 0)
	case "down", "j":
		s.row = min(s.row+1, last)
	case "enter", "left", "right", "space":
		switch {
		case s.row == rowPrefer:
			by := 1
			if k == "left" {
				by = len(preferences) - 1
			}
			return a.changePreference(by)
		case s.row == rowShortest:
			by := 1
			if k == "left" {
				by = len(shortest) - 1
			}
			return a.changeShortest(by)
		case s.row == rowAhead || s.row == rowBatch:
			by := 1
			if k == "left" {
				by = -1
			}
			c := a.o.Config
			if s.row == rowAhead {
				c.MixAhead = nextAmount(a.ahead(), by)
			} else {
				c.MixBatch = nextAmount(a.batch(), by)
			}
			return a.changeMix(c)
		case s.row == rowGain:
			by := 1
			if k == "left" {
				by = len(gains) - 1
			}
			return a.changeGain(by)
		case s.row == rowBoost:
			by := 1
			if k == "left" {
				by = -1
			}
			return a.changeBoost(by)
		case s.row == rowCovers:
			by := 1
			if k == "left" {
				by = len(cover.Ways) - 1
			}
			return a.changeCovers(by)
		case s.row == rowTheme:
			a.chooseTheme()
		case s.row == rowTabs:
			return a.changeTabSite(1) // there are two
		case s.row == rowServer && k == "enter":
			return a.openServer()
		case s.row == last && k == "enter":
			a.addLibrary()
		}
	case "a":
		a.addLibrary()
	case "x", "delete":
		if s.row < rowLibraries || s.row == last {
			return nil
		}
		sh := a.shelves[s.row-rowLibraries]
		if remove != sh.name() {
			s.remove = sh.name()
			return nil
		}
		return a.removeLibrary(sh)
	}
	return nil
}

func (a *App) addLibrary() { a.setup = newSetup(a.theme, false, a.o) }

func (a *App) changePreference(by int) tea.Cmd {
	i := slices.IndexFunc(preferences, func(p struct {
		is         music.Prefer
		name, note string
	}) bool {
		return p.is == a.prefer()
	})
	c := a.o.Config
	c.PreferCopy = string(preferences[(i+by)%len(preferences)].is)
	ok, cmd := a.save(c)
	if !ok {
		return cmd
	}
	a.forgetTracks()
	return a.moved()
}

func (a *App) removeLibrary(sh *shelf) tea.Cmd {
	if a.through(sh.cfg) {
		return a.say(sh.name()+" comes from the idelia server, which all your devices use", false)
	}
	c := a.o.Config
	c.Libraries = slices.DeleteFunc(slices.Clone(c.Libraries), func(l config.Library) bool { return l.Name == sh.name() })
	if c.View == sh.name() || len(c.Libraries) == 1 {
		c.View = ""
	}
	ok, cmd := a.save(c)
	if !ok {
		return cmd
	}
	sh.cancel()
	if f, ok := sh.lib.(interface{ Forget() }); ok {
		f.Forget()
	}
	a.shelves = slices.DeleteFunc(a.shelves, func(x *shelf) bool { return x == sh })
	a.settings.row = min(a.settings.row, len(a.shelves)+rowLibraries)
	a.forgetTracks()
	a.picks = picks{}
	a.arrange()
	if len(a.shelves) == 0 {
		a.settings = nil
		a.setup = newSetup(a.theme, true, a.o)
	}
	return a.moved()
}

// setting is a row of the settings screen.
type setting struct {
	group       string // the heading above it; empty for that of the row before
	name, value string
	choice      bool   // left and right change it
	help        string // shown while the row is selected
}

// settingRows returns the rows, in the order of their numbers.
func (a *App) settingRows() []setting {
	prefer := preferences[slices.IndexFunc(preferences, func(p struct {
		is         music.Prefer
		name, note string
	}) bool {
		return p.is == a.prefer()
	})]
	gain := gains[slices.IndexFunc(gains, func(x struct {
		is         player.GainMode
		name, note string
	}) bool {
		return x.is == a.gain().Mode
	})]
	boost := "All music plays louder or quieter by this much."
	if gain.is == player.GainOff {
		boost = "This has no effect while “Equal loudness” is off."
	}
	short := "Shuffle and radio leave these tracks out."
	if a.shortest() == 0 {
		short = "Shuffle and radio play tracks of any length."
	}
	rows := []setting{
		rowPrefer:   {"Playback", "Preferred copy", prefer.name, true, prefer.note},
		rowGain:     {"", "Equal loudness", gain.name, true, gain.note},
		rowBoost:    {"", "Loudness change", a.boostName(), true, boost},
		rowShortest: {"Shuffle and radio", "Skip short tracks", a.shortestName(), true, short},
		rowAhead:    {"", "Tracks ahead", fmt.Sprint(a.ahead()), true, "idelia adds tracks when fewer than this many are left."},
		rowBatch:    {"", "Tracks per refill", fmt.Sprint(a.batch()), true, "idelia adds this many tracks each time."},
		rowCovers:   {"Display", "Covers", coverNames[a.covers()], true, a.coverNote()},
		rowTheme:    {"", "Colours", a.theme.Name, false, "Press Enter to choose a theme."},
		rowTabs:     {"Connections", "Guitar tabs", tabSites[a.tabSite()].name, true, "The T key searches this site for the track."},
		rowServer:   a.serverRow(),
	}
	for i, sh := range a.shelves {
		x := setting{name: sh.name(), value: plural(len(sh.albums), "album"), help: "Press x to remove this library from idelia. Your music files stay."}
		if i == 0 {
			x.group = "Libraries"
		}
		if a.through(sh.cfg) {
			x.help = "This library comes from the idelia server."
		}
		switch {
		case a.settings.remove == sh.name():
			x.value = "Press x again to remove"
		case sh.err != nil:
			x.value, x.help = "✕ "+sh.err.Error(), capital(sh.err.Error())
		case sh.loading:
			x.value += ", loading…"
		}
		if sh.cfg.Apart && sh.err == nil && a.settings.remove != sh.name() {
			x.value += ", kept apart"
		}
		rows = append(rows, x)
	}
	return append(rows, setting{name: "+ Add a library", help: "Add a music server or a folder."})
}

// settingsView has one line for each setting, and explains the selected one at
// the bottom.
func (a *App) settingsView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	s, rows := a.settings, a.settingRows()
	names := min(20, iw*2/5) // the width of the first column
	muted := func(text string) string { return a.fg(a.theme.Muted).Render(ansi.Truncate(" "+text, iw, "…")) }
	var lines []string
	selected := 0
	for i, x := range rows {
		if x.group != "" {
			if i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, muted(x.group))
		}
		text := "   " + x.name
		if x.value != "" {
			value := "  " + x.value
			if x.choice && i == s.row {
				value = "‹ " + x.value + " ›"
			}
			text = "   " + col(x.name, names) + "  " + value
		}
		if text = col(text, iw); i == s.row {
			selected = len(lines)
			text = lipgloss.NewStyle().Foreground(a.theme.SelectedFg).Background(a.theme.SelectedBg).Render(text)
		} else {
			text = a.fg(a.theme.Fg).Render(text)
		}
		lines = append(lines, text)
	}

	var help []string
	text := strings.Split(ansi.Wrap(rows[s.row].help, max(iw-2, 1), ""), "\n")
	switch text = text[:min(len(text), 2)]; {
	case ih >= 12: // always as high, so that the rest stays where it is
		help = []string{a.fg(a.theme.Border).Render(strings.Repeat("─", iw)), muted(text[0]), ""}
		if len(text) > 1 {
			help[2] = muted(text[1])
		}
	case ih >= 5:
		for _, x := range text {
			help = append(help, muted(x))
		}
	}
	room := max(ih-len(help), 1)
	from := max(selected-room+1, 0)
	lines = lines[from:min(from+room, len(lines))]
	for len(lines) < room {
		lines = append(lines, "")
	}
	return panel.Render(a.theme, panel.Opts{Title: "Settings", Counter: fmt.Sprintf("%d of %d", s.row+1, len(rows)), Focused: true, Width: w, Height: h},
		lipgloss.JoinVertical(lipgloss.Left, append(lines, help...)...))
}

// chooseTheme shows the themes, each at once when the cursor is on it.
func (a *App) chooseTheme() {
	was := a.theme
	var items []menuItem
	at := 0
	for i, name := range theme.Names() {
		note := ""
		if name == was.Name {
			at, note = i, "now"
		}
		items = append(items, menuItem{label: name, part: note, run: func() tea.Cmd {
			c := a.o.Config
			c.Theme = name
			ok, cmd := a.save(c)
			if !ok {
				a.theme = was
			}
			return cmd
		}})
	}
	a.choose("Colours", items, nil)
	a.menu.list.Select(fmt.Sprint(at))
	a.menu.moved = func(x menuItem) { a.theme, _ = theme.Get(x.label, a.o.Look) }
	a.menu.leave = func() tea.Cmd { a.theme = was; return nil }
}
