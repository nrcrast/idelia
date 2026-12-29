package ui

import (
	"net/url"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/music"
)

// tabSites are where guitar tabs are searched for. The first is the default.
var tabSites = []struct{ is, name, address string }{
	{"ultimate-guitar", "Ultimate Guitar", "https://www.ultimate-guitar.com/search.php?search_type=title&value="},
	{"songsterr", "Songsterr", "https://www.songsterr.com/?pattern="},
}

func (a *App) tabSite() int {
	for i, x := range tabSites {
		if x.is == a.o.Config.GuitarTabs {
			return i
		}
	}
	return 0
}

func (a *App) changeTabSite(by int) tea.Cmd {
	c := a.o.Config
	c.GuitarTabs = tabSites[(a.tabSite()+by)%len(tabSites)].is
	_, cmd := a.save(c)
	return cmd
}

var (
	// aVersion is what tells one recording from another, but not one song.
	aVersion = regexp.MustCompile(`(?i)\s*(?:[(\[][^()\[\]]*\b(?:remaster(?:ed)?|live|version|mix|remix|mono|stereo|demo|edit|bonus|take|feat|ft|featuring)\b[^()\[\]]*[)\]]|\s-\s.*\b(?:remaster(?:ed)?|live|version|mix|mono|stereo|demo|edit)\b.*$)`)
	aGuest   = regexp.MustCompile(`(?i)\s+(?:feat\.?|ft\.?|featuring)\s.*$`)
)

// song returns what to search for: the artist without guests, and the title
// without what is only about the recording.
func song(t music.Track) string {
	short := func(s string, cut *regexp.Regexp) string {
		if c := strings.TrimSpace(cut.ReplaceAllString(s, "")); c != "" {
			return c
		}
		return s
	}
	return strings.TrimSpace(short(t.Artist, aGuest) + " " + short(short(t.Title, aVersion), aGuest))
}

// openTabs searches for guitar tabs of what plays, in the user's browser.
func (a *App) openTabs() tea.Cmd {
	s := a.player.State()
	if s.Count == 0 {
		return a.say("Guitar tabs are for what plays, and nothing does", false)
	}
	site := tabSites[a.tabSite()]
	what := song(s.Track)
	link, open := site.address+url.QueryEscape(what), a.o.OpenLink
	if open == nil {
		return a.say("Open "+link, false)
	}
	return func() tea.Msg { return linkMsg{site.name, what, link, open(link)} }
}
