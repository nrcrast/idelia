package ui

import (
	"fmt"
	"slices"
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
	{music.PreferLossless, "Lossless first", "A lossless copy (such as FLAC) before a lossy one (such as MP3). Between equals, the files on this computer."},
	{music.PreferLocal, "This computer first", "The files on this computer, whatever their quality."},
	{music.PreferServer, "Server first", "The server's copy, whatever its quality."},
}

// shortest are the choices for tracks to leave out when everything is
// shuffled.
var shortest = []struct {
	seconds int
	name    string
}{{0, "Play all tracks"}, {30, "Leave out tracks under 30 seconds"}, {60, "Leave out tracks under a minute"}, {120, "Leave out tracks under 2 minutes"}}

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
	{player.GainOff, "Off", "Everything plays as it is in the files."},
	{player.GainAuto, "Automatic", "By album when an album plays, by track in a shuffle or a mixed playlist."},
	{player.GainTrack, "By track", "Every track is equally loud, also the quiet ones of an album."},
	{player.GainAlbum, "By album", "Every album is equally loud; its quiet tracks stay quieter."},
}

const maxBoost = 12 // decibels

// The rows of the settings screen. Adding a library comes after the last one.
const (
	rowPrefer = iota
	rowShortest
	rowAhead
	rowBatch
	rowGain
	rowBoost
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
	switch g := a.gain(); {
	case g.Mode == player.GainOff:
		return "not used while this is off"
	case g.Boost > 0:
		return fmt.Sprintf("%d dB louder", g.Boost)
	case g.Boost < 0:
		return fmt.Sprintf("%d dB quieter", -g.Boost)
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
	return "Leave out tracks under " + clock(a.shortest())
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

func (a *App) settingsView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	s := a.settings
	line := func(row int, text string) string {
		text = col(" "+text, iw)
		if s.row == row {
			return lipgloss.NewStyle().Foreground(a.theme.SelectedFg).Background(a.theme.SelectedBg).Render(text)
		}
		return a.fg(a.theme.Fg).Render(text)
	}
	muted := func(text string) string { return a.fg(a.theme.Muted).Render(ansi.Truncate(" "+text, iw, "…")) }
	var name, note string
	for _, p := range preferences {
		if p.is == a.prefer() {
			name, note = p.name, p.note
		}
	}
	var gainName, gainNote string
	for _, x := range gains {
		if x.is == a.gain().Mode {
			gainName, gainNote = x.name, x.note
		}
	}
	lines := []string{muted("When several libraries have an album, play:"), line(rowPrefer, "‹ "+name+" ›"), muted(note), "",
		muted("When everything is shuffled, and in a radio:"), line(rowShortest, "‹ "+a.shortestName()+" ›"),
		line(rowAhead, fmt.Sprintf("‹ Keep at least %d tracks ahead ›", a.ahead())), line(rowBatch, fmt.Sprintf("‹ Add %d tracks at a time ›", a.batch())), "",
		muted("Even out loudness (ReplayGain):"), line(rowGain, "‹ "+gainName+" ›"), muted(gainNote), line(rowBoost, "‹ Overall: "+a.boostName()+" ›"), "",
		muted("Covers:"), line(rowCovers, "‹ "+coverNames[a.covers()]+" ›"), muted(a.coverNote()), "",
		muted("Colours:"), line(rowTheme, a.theme.Name+" …"), "",
		muted("Guitar tabs, with T:"), line(rowTabs, "‹ "+tabSites[a.tabSite()].name+" ›"), "",
		muted("Shared with your other devices:"), line(rowServer, a.serverRow()), "", muted("Libraries")}
	selected := 1
	switch s.row {
	case rowShortest:
		selected = 5
	case rowAhead:
		selected = 6
	case rowBatch:
		selected = 7
	case rowGain:
		selected = 11 // with its note
	case rowBoost:
		selected = 12
	case rowCovers:
		selected = 16 // with its note
	case rowTheme:
		selected = 19
	case rowTabs:
		selected = 22
	case rowServer:
		selected = 25
	}
	for i, sh := range a.shelves {
		text := col(sh.name(), 20) + "  "
		switch {
		case s.remove == sh.name():
			text += "Press x again to remove it from idelia. The music itself stays."
		case sh.err != nil:
			text += "✕ " + sh.err.Error()
		case sh.loading:
			text += plural(len(sh.albums), "album") + ", loading…"
		default:
			text += plural(len(sh.albums), "album")
		}
		if sh.cfg.Apart && s.remove != sh.name() {
			text += ", kept apart"
		}
		if s.row == i+rowLibraries {
			selected = len(lines)
		}
		lines = append(lines, line(i+rowLibraries, text))
	}
	if s.row == len(a.shelves)+rowLibraries {
		selected = len(lines)
	}
	lines = append(lines, line(len(a.shelves)+rowLibraries, "+ Add a library"))
	from := max(selected-ih+1, 0)
	lines = lines[from:min(from+ih, len(lines))]
	return panel.Render(a.theme, panel.Opts{Title: "Settings", Counter: fmt.Sprintf("%d of %d", s.row+1, len(a.shelves)+rowLibraries+1), Focused: true, Width: w, Height: h},
		lipgloss.JoinVertical(lipgloss.Left, lines...))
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
