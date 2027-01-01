package app_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// memory is a browser's storage.
type memory struct {
	mu sync.Mutex
	m  map[string]string
}

func (m *memory) Get(name string) string { m.mu.Lock(); defer m.mu.Unlock(); return m.m[name] }
func (m *memory) Set(name, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.m == nil {
		m.m = map[string]string{}
	}
	m.m[name] = text
	return nil
}

func (m *memory) has(text string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.m {
		if text != "" && strings.Contains(x, text) {
			return true
		}
	}
	return false
}

// openPage opens idelia in a tab. from is the server that the page is from.
func openPage(t *testing.T, k page.Kept, from string) *screen {
	t.Helper()
	return openPageAs(t, k, from, theme.Terminal{}, 120, 44)
}

func openPageAs(t *testing.T, k page.Kept, from string, look theme.Terminal, w, h int) *screen {
	t.Helper()
	a := &page.App{Kept: k, Name: "Firefox on Linux"}
	o, err := a.Options(context.Background(), from)
	if err != nil {
		t.Fatal(err)
	}
	p := player.New(player.Options{Source: a.Servers.Source, Check: a.Servers.Check, Report: a.Servers.Report, Args: []string{"--ao=null"}}, player.Saved{Volume: 50})
	o.Player, o.Static, o.Keep, o.CheckEvery = p, true, func() error { return nil }, 100*time.Millisecond
	if look != (theme.Terminal{}) {
		o.Look = look
	}
	x, err := ui.New(o)
	if err != nil {
		t.Fatal(err)
	}
	s := &screen{t: t, w: w, h: h}
	s.prog = tea.NewProgram(model{x, s}, tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithWindowSize(w, h))
	done := make(chan struct{})
	go func() { _, _ = s.prog.Run(); close(done) }()
	s.quit = sync.OnceFunc(func() { s.prog.Quit(); <-done; p.Close() })
	t.Cleanup(s.quit)
	return s
}

// withCode types a code on the first screen, which asks for a login first.
func (s *screen) withCode(code string) {
	s.sees("Sign in with", "User name")
	s.press("up", "right")
	s.sees("Code  ") // the field
	s.press("down")
	s.paste(code)
	s.press("enter")
}

// A browser pairs with a code, plays and shares through the server, and never
// has the music server's login.
func TestPageWithServer(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newServer(t)
	login := mustLoad(t, h.dir+"/config.yaml").Libraries[0]
	other := h.client(t)
	browser, tab := &memory{}, &memory{}
	s := openPage(t, page.Kept{Tab: tab, Browser: browser}, h.web.URL)
	s.sees("idelia server", h.web.URL, "Code")
	s.withCode("WRONG")
	s.sees("this code isn't valid")
	for range 5 {
		s.press("backspace")
	}
	s.paste(h.code(t))
	s.press("enter")
	s.sees("1 Home")
	key := func() string {
		c, _ := page.Kept{Tab: tab, Browser: browser}.Config()
		return c.Server.Key
	}
	if key() == "" || browser.has(key()) {
		t.Error("the key isn't in the tab alone")
	}
	if tab.has(login.Token) || browser.has(login.Token) {
		t.Error("the browser has the login")
	}
	s.press("2")
	s.sees("Alpha")
	s.press("enter")
	s.sees("Playing · 1 of 8")
	s.runs(1)

	// A wish from another device shows up here.
	if _, err := other.Sync(context.Background(), share.Request{Version: share.Version, Changes: []share.Change{wants("a", "Somebody", "Elsewhere")}}); err != nil {
		t.Fatal(err)
	}
	s.press("7")
	s.sees("Elsewhere")
	s.quit()

	// Another tab asks for a code again, at the same address.
	s = openPage(t, page.Kept{Tab: &memory{}, Browser: browser}, "")
	s.sees("Code", h.web.URL)
	s.quit()

	// This tab goes on. With "Stay signed in", others do as well.
	s = openPage(t, page.Kept{Tab: tab, Browser: browser}, h.web.URL)
	s.toServer()
	s.sees("Stay signed in", "this one", "Sign out")
	s.press("G", "up", "enter")
	s.sees("stays signed in")
	s.quit()
	if !browser.has(key()) || browser.has(login.Token) {
		t.Error("the browser hasn't kept the key, or has the login")
	}
	next := &memory{}
	s = openPage(t, page.Kept{Tab: next, Browser: browser}, h.web.URL)
	s.press("2")
	s.sees("Alpha")

	// Signing out ends the key, and leaves nothing behind.
	was := config.Server{URL: h.web.URL, Key: key()}
	s.toServer()
	s.sees("Sign out")
	s.press("G", "enter")
	s.sees("Sign out of the idelia server?")
	s.press("down", "enter")
	s.sees("Code")
	x, _ := api.At(was.URL, was.Key)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := x.Devices(context.Background()); err == api.ErrKey {
			break
		} else if time.Now().After(end) {
			t.Fatal("the key still works: ", err)
		}
	}
	s.quit()
	if browser.has(was.Key) || next.has(was.Key) || browser.has("Elsewhere") || next.has("Elsewhere") {
		t.Error("something is left in the browser")
	}
}

// What comes from the server after signing out isn't kept, nor are settings that
// other devices share.
func TestSigningOutDuringSync(t *testing.T) {
	t.Parallel()
	h := newServer(t)
	at := h.access(t)
	ctx := context.Background()
	browser, tab := &memory{}, &memory{}
	k := page.Kept{Tab: tab, Browser: browser}
	c := config.Config{Server: at, ListenBrainz: "somebody", Suggestions: config.Suggestions{Without: []string{"Polka"}}}
	if err := k.Save(c); err != nil {
		t.Fatal(err)
	}
	if browser.has("Polka") || browser.has("somebody") || !tab.has("Polka") {
		t.Error("shared settings stay without being signed in")
	}
	if err := k.Stay(true); err != nil {
		t.Fatal(err)
	}
	a := &page.App{Kept: k, Name: "x"}
	o, err := a.Options(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := o.SaveReactions(suggest.Reactions{Wishes: []suggest.Wish{{Artist: "Somebody", Album: "Elsewhere"}}}); err != nil || !browser.has("Elsewhere") {
		t.Fatal("not kept: ", err)
	}
	if _, err := o.Share(config.Config{}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Shared.Sync(ctx, false); err != nil {
		t.Fatal(err)
	}
	if browser.has("Elsewhere") || tab.has("Elsewhere") {
		t.Error("a sync brought the wishes back")
	}
	if s, err := h.client(t).Setup(ctx); err != nil || len(s.Libraries) == 0 || s.Libraries[0].User != "" {
		t.Errorf("%v %+v", err, s)
	}
}

// The first device of a new server can be a browser. The music server's login
// that is typed there goes to the idelia server, and isn't kept in the page.
func TestPageSetsUpServer(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.run(t)
	browser, tab := &memory{}, &memory{}
	s := openPage(t, page.Kept{Tab: tab, Browser: browser}, h.web.URL)
	s.withCode(h.code(t))
	s.sees("User name", "Only the idelia server gets")
	s.paste(h.srv.URL)
	s.press("tab")
	s.paste(subsonictest.User)
	s.press("tab")
	s.paste(subsonictest.Password)
	s.press("enter")
	s.sees("1 Home")
	s.press("2")
	s.sees("Alpha")
	login := mustLoad(t, h.dir+"/config.yaml").Libraries[0]
	if login.URL != h.srv.URL || login.Token == "" || tab.has(login.Token) || browser.has(login.Token) || tab.has(h.srv.URL) {
		t.Errorf("the server has %q, or the browser has the login", login.URL)
	}
}

// Without an idelia server, a page works with the music server alone. The login
// stays in the browser only if that was chosen.
func TestPageAlone(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	for _, stay := range []bool{false, true} {
		browser, tab := &memory{}, &memory{}
		k := page.Kept{Tab: tab, Browser: browser}
		s := openPage(t, k, "")
		s.sees("Music server", "idelia server", "User name", "○ Stay signed in")
		s.paste(h.srv.URL)
		s.press("tab")
		s.paste(subsonictest.User)
		s.press("tab")
		s.paste(subsonictest.Password)
		if stay {
			s.press("tab", "space")
			s.sees("● Stay signed in")
		}
		s.press("enter")
		s.sees("1 Home")
		s.press("2")
		s.sees("Alpha")
		c, _ := k.Config()
		if kept := browser.has(c.Libraries[0].Token); kept != stay {
			t.Errorf("stay signed in %v: the login is kept: %v", stay, kept)
		}
		s.quit()
	}
}

// The week's list is on Home also if it comes while the albums are being read,
// as after pairing with a large library.
func TestWeekComesBeforeAlbums(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newServer(t)
	other := h.client(t)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if a, err := other.Sync(context.Background(), share.Request{Version: share.Version}); err == nil && a.Lists != nil && !a.Making {
			break
		} else if time.Now().After(end) {
			t.Fatal("the server has no lists: ", err)
		}
	}
	release := h.srv.HoldLists()
	s := openPage(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL)
	s.withCode(h.code(t))
	s.sees("1 Home")
	time.Sleep(time.Second) // the lists are here now
	release()
	s.sees("This week", "Newcomer 0")
}
