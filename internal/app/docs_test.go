package app_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/page"
)

// Help opens the part of the documentation about the screen it was opened on.
func TestDocsFromHelp(t *testing.T) {
	t.Parallel()
	o, _ := twoLibraries(t, time.Minute)
	links := make(chan string, 9)
	o.OpenLink = func(l string) error { links <- l; return nil }
	s := start(t, 130, 40, o)
	s.sees("3 albums")
	for _, x := range []struct{ key, part string }{{"1", "home"}, {"4", "playlists"}, {"7", "new-music"}, {"s", "settings"}} {
		s.press(x.key, "?")
		s.sees("idelia.cra.st/docs", "enter documentation")
		s.press("enter")
		s.sees("The documentation opens in your browser")
		if l := <-links; l != "https://idelia.cra.st/docs/usage#"+x.part {
			t.Errorf("after %s it opened %s", x.key, l)
		}
		s.press("esc")
	}
}

func TestDocsFromSetup(t *testing.T) {
	t.Parallel()
	links := make(chan string, 1)
	o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "none.yaml"), OpenLink: func(l string) error { links <- l; return errors.New("no browser") }}
	s := startHome(t, 80, 24, o)
	s.sees("Where is your music?", "idelia.cra.st/docs")
	s.press("up", "enter") // the last button
	if l := <-links; l != "https://idelia.cra.st/docs/usage#the-first-start" {
		t.Errorf("it opened %s", l)
	}
	s.sees("No browser opened. The page is", "the-first-start")
	s.press("left", "left", "enter") // Add, with nothing typed
	s.sees("✕")
}

// The page opens the part about browsers, where it asks for an idelia server.
func TestDocsFromPage(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newServer(t)
	s := openPage(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL)
	s.sees("Sign in with", "idelia.cra.st/docs")
	s.press("down", "down", "down", "down", "down", "enter")
	s.sees("idelia.cra.st/docs/server#in-the-browser")
}
