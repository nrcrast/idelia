package ui

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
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

// settings is the settings screen. Its rows are the preference, the
// libraries, and adding a library.
type settings struct {
	row    int
	remove string // the library to remove when x is pressed again
}

func (a *App) prefer() music.Prefer { return music.Prefer(a.o.Config.PreferCopy).Valid() }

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
	last := len(a.shelves) + 1
	remove := s.remove
	s.remove = ""
	switch k {
	case "esc", "s", "q":
		a.settings = nil
	case "up", "k":
		s.row = max(s.row-1, 0)
	case "down", "j":
		s.row = min(s.row+1, last)
	case "enter", "left", "right", " ":
		switch {
		case s.row == 0:
			by := 1
			if k == "left" {
				by = len(preferences) - 1
			}
			return a.changePreference(by)
		case s.row == last && k == "enter":
			a.addLibrary()
		}
	case "a":
		a.addLibrary()
	case "x", "delete":
		if s.row == 0 || s.row == last {
			return nil
		}
		sh := a.shelves[s.row-1]
		if remove != sh.name() {
			s.remove = sh.name()
			return nil
		}
		return a.removeLibrary(sh)
	}
	return nil
}

func (a *App) addLibrary() { a.setup = newSetup(a.theme, false, a.o.Static) }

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
	a.settings.row = min(a.settings.row, len(a.shelves)+1)
	a.forgetTracks()
	a.picks = picks{}
	a.arrange()
	if len(a.shelves) == 0 {
		a.settings = nil
		a.setup = newSetup(a.theme, true, a.o.Static)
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
	lines := []string{muted("When several libraries have an album, play:"), line(0, "‹ "+name+" ›"), muted(note), "", muted("Libraries")}
	selected := 1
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
		if s.row == i+1 {
			selected = len(lines)
		}
		lines = append(lines, line(i+1, text))
	}
	if s.row == len(a.shelves)+1 {
		selected = len(lines)
	}
	lines = append(lines, line(len(a.shelves)+1, "+ Add a library"))
	from := max(selected-ih+1, 0)
	lines = lines[from:min(from+ih, len(lines))]
	return panel.Render(a.theme, panel.Opts{Title: "Settings", Counter: fmt.Sprintf("%d of %d", s.row+1, len(a.shelves)+2), Focused: true, Width: w, Height: h},
		lipgloss.JoinVertical(lipgloss.Left, lines...))
}
