package ui

import (
	"errors"

	tea "charm.land/bubbletea/v2"
)

// docsAt is where the documentation is, as people type it.
const docsAt = "idelia.cra.st/docs"

// docsPart is a part of the documentation: its name, its page and its heading.
type docsPart struct{ name, page, heading string }

var (
	docsStart    = docsPart{"First start", "libraries", "first-start"}
	docsBrowser  = docsPart{"Web player", "server", "web-player"}
	docsServer   = docsPart{"idelia server", "server", ""}
	docsSettings = docsPart{"Settings", "settings", ""}
	docsLyrics   = docsPart{"Lyrics", "playing", "lyrics"}
	docsTabs     = [...]docsPart{
		tabHome:        {"Home", "home", ""},
		tabAlbums:      {"Albums and artists", "albums", ""},
		tabArtists:     {"Albums and artists", "albums", ""},
		tabPlaylists:   {"Playlists", "playlists", ""},
		tabSearch:      {"Search", "albums", "search"},
		tabQueue:       {"Playing", "playing", ""},
		tabSuggestions: {"Suggestions", "suggestions", ""},
	}
)

func (p docsPart) address() string {
	at := "https://" + docsAt + "/" + p.page
	if p.heading != "" {
		at += "#" + p.heading
	}
	return at
}

// docsHere returns the part about the screen that the help was opened on.
func (a *App) docsHere() docsPart {
	switch {
	case a.settings != nil && a.settings.row == rowServer:
		return docsServer
	case a.settings != nil:
		return docsSettings
	case a.tab == tabQueue && a.words.on:
		return docsLyrics
	}
	return docsTabs[a.tab]
}

var errNoBrowser = errors.New("there is no browser")

// openDocs shows a part in the user's browser.
func openDocs(p docsPart, open func(string) error) tea.Cmd {
	return func() tea.Msg {
		m := linkMsg{site: "The documentation", what: p.name, link: p.address()}
		if open != nil {
			m.err = open(m.link)
		} else {
			m.err = errNoBrowser
		}
		return m
	}
}
