package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/suggest"
)

// computer is one that uses h.
func (h *aServer) computer(t *testing.T, change ...func(*config.Config)) app.Options {
	t.Helper()
	o := withApart(t, h.srv, func(c *config.Config) {
		c.Server = h.access(t)
		c.Suggestions.HandOver = []string{"false"} // isn't used
	})
	c := mustLoad(t, o.ConfigPath)
	for _, f := range change {
		f(&c)
	}
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	o.CheckEvery = 100 * time.Millisecond
	return o
}

func beside(o app.Options, name string) string { return filepath.Join(filepath.Dir(o.QueuePath), name) }

func TestTwoComputers(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newServer(t)
	one := h.computer(t, func(c *config.Config) { c.Suggestions.Taste = 2 })
	two := h.computer(t)
	for o, r := range map[string]string{
		beside(one, "reactions.json"): `{"Wishes":[{"Artist":"Old One","Album":"Debut"}]}`,
		beside(two, "reactions.json"): `{"Wishes":[{"Artist":"Old Two","Album":"Debut"},{"Artist":"OLD ONE","Album":"Debut"}]}`,
	} {
		if err := os.WriteFile(o, []byte(r), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// One joins: its wish goes to the server, and the list comes from there.
	s := startHome(t, 150, 40, one)
	s.press("7")
	s.sees("This week", "Newcomer 0", "Hit 0", "Wishlist", "Old One")
	h.until(t, "one's wish", func(m suggest.Message) bool { return len(m.Wishes) == 1 && len(m.Tracks) > 0 })
	s.press("g", "w")
	s.sees("is on your wishlist")
	h.until(t, "a new wish", func(m suggest.Message) bool { return len(m.Wishes) == 2 })
	s.press("t")
	s.sees("idelia server", "has no effect")
	s.press("esc")

	// Two joins: both have all, and one's settings.
	s2 := startHome(t, 150, 40, two)
	s2.press("7")
	s2.sees("Old One", "Old Two", "wishlist ·")
	saved(t, two.ConfigPath, func(c config.Config) bool { return c.Suggestions.Taste == 2 && len(c.Suggestions.HandOver) == 1 })
	h.until(t, "both", func(m suggest.Message) bool { return len(m.Wishes) == 3 })
	s2.quit()

	// Without a connection it works on, also over a new start.
	h.away.Store(true)
	s2 = startHome(t, 150, 40, two)
	// The message about it may give way to another one; this stays. It is
	// drawn when the menu opens.
	s2.press("7")
	for range 400 {
		s2.press("t")
		s2.sees("Suggestions · settings")
		if strings.Contains(s2.now(), "can't be reached; idelia will try again") {
			break
		}
		s2.press("esc")
		time.Sleep(10 * time.Millisecond)
	}
	s2.sees("can't be reached; idelia will try again")
	s2.press("esc")
	s2.sees("This week")
	s2.press("g", "x")
	s2.sees("Newcomer 0 won't be suggested again")
	s2.quit()
	s2 = startHome(t, 150, 40, two)
	s2.press("7")
	s2.sees("New artists", "Old Two")
	s2.loses("This week         Newcomer 0")
	if len(h.handed().Hidden) != 0 {
		t.Error("the server has it already")
	}
	h.away.Store(false)
	h.until(t, "the change made alone", func(m suggest.Message) bool { return len(m.Hidden) == 1 })
	s.loses("This week         Newcomer 0") // on the other one as well

	// Taking back works after a sync.
	s2.press("7", "g", "y")
	s2.sees("because you know them. Press u to undo")
	time.Sleep(700 * time.Millisecond)
	s2.press("u")
	s2.sees("Taken back")
}

func TestServerIsAskedAgain(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.setUp(t)
	h.z.down.Store(true)
	h.hour = time.Hour // or a slow machine is always making them
	h.run(t)
	o := h.computer(t)
	s := startHome(t, 150, 40, o)
	s.press("7")
	s.sees("no lists from the idelia server yet", "Press r")
	s.quit()
	// A list from before joining is shown until there is one.
	own := `[{"Monday":"` + suggest.Monday(time.Now()).Format(time.DateOnly) + `","Tracks":[{"Title":"Mine","Artist":"Before"}]}]`
	if err := os.WriteFile(beside(o, "weeks.json"), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	s = startHome(t, 150, 40, o)
	s.press("7")
	s.sees("This week", "Before", "Mine")
	h.z.down.Store(false)
	s.press("r")
	s.sees("This week", "Newcomer 0")
	// It makes them anew with other settings; this computer never does.
	s.press("t", "right", "esc")
	s.sees("The idelia server is making new lists")
	kept(t, filepath.Join(h.dir, "shared.json"), `"Taste":4`)
	if b, _ := os.ReadFile(beside(o, "weeks.json")); string(b) != own {
		t.Errorf("made a list itself: %s", b)
	}
}
