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

// TestMain lets this program be the hub's, as it is started over SSH.
func TestMain(m *testing.M) {
	if dir := os.Getenv("IDELIA_TEST_HUB"); dir != "" {
		os.Exit(hubProcess(dir))
	}
	os.Exit(m.Run())
}

// computer is one that uses h.
func (h *aHub) computer(t *testing.T, change ...func(*config.Config)) app.Options {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(h.o.StateDir)
	if err := os.WriteFile(filepath.Join(dir, "lb"), []byte(h.lb), 0o600); err != nil {
		t.Fatal(err)
	}
	o := withApart(t, h.srv, func(c *config.Config) {
		c.Hub = []string{"/bin/sh", "-c", `[ -e "$1/off" ] && { echo "no route" >&2; exit 255; }; IDELIA_TEST_HUB="$1" exec "$2" "$3" "$4"`, "sh", dir, exe, h.o.ConfigPath, h.o.CacheDir}
		c.Suggestions.HandOver = []string{"false"} // isn't used
	})
	c, err := config.Load(o.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range change {
		f(&c)
	}
	if err := config.Save(o.ConfigPath, c); err != nil {
		t.Fatal(err)
	}
	o.CheckEvery = 100 * time.Millisecond
	return o
}

func (h *aHub) off(t *testing.T, off bool) {
	t.Helper()
	p := filepath.Join(filepath.Dir(h.o.StateDir), "off")
	os.Remove(p)
	if off {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func (h *aHub) until(t *testing.T, what string, ok func(suggest.Message) bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(h.handed()); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: %+v", what, h.handed())
		}
	}
}

func beside(o app.Options, name string) string { return filepath.Join(filepath.Dir(o.QueuePath), name) }

func TestTwoComputers(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newHub(t)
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

	// One joins: its wish goes to the hub, and the list comes from there.
	s := startHome(t, 150, 40, one)
	s.press("7")
	s.sees("This week", "Newcomer 0", "Hit 0", "Wishlist", "Old One")
	h.until(t, "one's wish", func(m suggest.Message) bool { return len(m.Wishes) == 1 && len(m.Tracks) > 0 })
	s.press("g", "w")
	s.sees("is on your wishlist")
	h.until(t, "a new wish", func(m suggest.Message) bool { return len(m.Wishes) == 2 })
	s.press("t")
	s.sees("Hub", "isn't used")
	s.press("esc")

	// Two joins: both have all, and one's settings.
	s2 := startHome(t, 150, 40, two)
	s2.press("7")
	s2.sees("Old One", "Old Two", "wishlist ·")
	saved(t, two.ConfigPath, func(c config.Config) bool { return c.Suggestions.Taste == 2 && len(c.Suggestions.HandOver) == 1 })
	h.until(t, "both", func(m suggest.Message) bool { return len(m.Wishes) == 3 })
	s2.quit()

	// Without a connection it works on, also over a new start.
	h.off(t, true)
	s2 = startHome(t, 150, 40, two)
	// The message about it may give way to another one; this stays. It is
	// drawn when the menu opens.
	s2.press("7")
	for range 400 {
		s2.press("t")
		s2.sees("New music · settings")
		if strings.Contains(s2.now(), "not reached; it is tried again") {
			break
		}
		s2.press("esc")
		time.Sleep(10 * time.Millisecond)
	}
	s2.sees("not reached; it is tried again")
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
		t.Error("the hub has it already")
	}
	h.off(t, false)
	h.until(t, "the change made alone", func(m suggest.Message) bool { return len(m.Hidden) == 1 })
	s.loses("This week         Newcomer 0") // on the other one as well

	// Taking back works after a sync.
	s2.press("7", "g", "y")
	s2.sees("as you know them; u takes that back")
	time.Sleep(700 * time.Millisecond)
	s2.press("u")
	s2.sees("Taken back")
}

func TestHubIsAskedAgain(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newHub(t)
	o := h.computer(t)
	s := startHome(t, 150, 40, o)
	s.press("7")
	s.sees("no lists from the hub yet", "Press r")
	s.quit()
	// A list from before joining is shown until there is one.
	own := `[{"Monday":"` + suggest.Monday(time.Now()).Format(time.DateOnly) + `","Tracks":[{"Title":"Mine","Artist":"Before"}]}]`
	if err := os.WriteFile(beside(o, "weeks.json"), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	s = startHome(t, 150, 40, o)
	s.press("7")
	s.sees("This week", "Before", "Mine")
	if h.z.asked.Load() != 0 {
		t.Error("ListenBrainz was asked")
	}
	s.press("r")
	s.sees("This week", "Newcomer 0")
	n := h.z.asked.Load()
	// The hub makes them anew with other settings; this computer never does.
	s.press("t", "right", "esc")
	s.sees("The hub makes the lists anew")
	h.until(t, "a list", func(m suggest.Message) bool { return len(m.Tracks) > 0 })
	kept(t, filepath.Join(h.o.StateDir, "hub.json"), `"Taste":4`)
	if b, _ := os.ReadFile(beside(o, "weeks.json")); string(b) != own {
		t.Errorf("made a list itself: %s", b)
	}
	if h.z.asked.Load() < n || strings.Contains(s.now(), "asking ListenBrainz") {
		t.Error(s.now())
	}
}
