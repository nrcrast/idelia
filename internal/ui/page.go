package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/subsonic"
)

// Page is what differs when idelia runs in a browser. With an idelia server,
// it gets the music through that, and never has the music server's login.
type Page struct {
	Server string // the address of the idelia server that the page is from, if it is
	// Stays reports whether the browser keeps keys and logins after the tab is
	// closed, and Stay changes that.
	Stays func() bool
	Stay  func(bool) error
}

// Through returns the libraries of an idelia server as a page uses them: at
// the server's address, with the device's key as password.
func Through(s config.Server, ls []api.Library) (out []config.Library) {
	for _, l := range ls {
		c := subsonic.NewCredentials(l.Name, s.Key)
		out = append(out, config.Library{Name: l.Name, Type: config.TypeSubsonic, URL: s.URL, User: c.User, Salt: c.Salt, Token: c.Token, Folder: l.Folder, Apart: l.Apart})
	}
	return out
}

// through reports whether a library comes through the idelia server.
func (a *App) through(l config.Library) bool {
	return a.o.Server != nil && l.Type == config.TypeSubsonic && l.URL == a.o.Server.Address()
}

// libraries returns those of a server that a page was paired with.
func libraries(ctx context.Context, s config.Server) ([]config.Library, error) {
	x, err := api.At(s.URL, s.Key)
	if err != nil {
		return nil, err
	}
	has, err := x.Setup(ctx)
	return Through(s, has.Libraries), err
}

// relibrary opens the libraries in the config instead of those before. What is
// in the queue stays there.
func (a *App) relibrary() tea.Cmd {
	for _, sh := range a.shelves {
		sh.cancel()
	}
	a.shelves, a.setup, a.settings, a.picks = nil, nil, nil, picks{}
	for _, l := range a.o.Config.Libraries {
		if err := a.open(l); err != nil {
			return a.say(err.Error(), true)
		}
	}
	if len(a.shelves) == 0 {
		a.forgetTracks()
		a.arrange()
		a.setup = newSetup(a.theme, true, a.o)
		return nil
	}
	return tea.Batch(a.reload(), a.askStay())
}

// askStay asks whether the browser keeps the login, if there is one.
func (a *App) askStay() tea.Cmd {
	if a.o.Page == nil || a.o.Page.Stays() || len(a.shelves) == 0 {
		return nil
	}
	a.choose("Stay signed in with this browser?", []menuItem{
		{label: "Until this tab is closed", part: "right for a computer that others use, too", run: func() tea.Cmd { return nil }},
		{label: "Stay signed in", run: func() tea.Cmd { return a.stay(true) }},
	}, nil)
	return nil
}

func (a *App) stay(on bool) tea.Cmd {
	if err := a.o.Page.Stay(on); err != nil {
		return a.say("The browser can't keep that: "+err.Error(), true)
	}
	if on {
		return a.say("This browser stays signed in", false)
	}
	return a.say("This browser is signed in until the tab is closed", false)
}
