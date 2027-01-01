package app_test

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/demo"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// shot is a screen as it was drawn, and the album whose cover is on it.
type shot struct{ name, drawn, cover string }

// still waits until nothing moves, and returns the screen with its colours.
func (s *screen) still() string {
	var is string
	for same := 0; same < 30; time.Sleep(10 * time.Millisecond) {
		if now := s.drawn(); now == is {
			same++
		} else {
			is, same = now, 0
		}
	}
	return is
}

// A Wednesday.
func pictureDay() time.Time { return time.Date(2026, 6, 17, 20, 0, 0, 0, time.Local) }

// invented starts servers with an invented library, and returns what makes
// options to use them.
func invented(t *testing.T, look theme.Terminal) (*subsonictest.Server, *httptest.Server, func(func(*config.Config)) app.Options) {
	srv := demo.Start()
	t.Cleanup(srv.Close)
	lb := httptest.NewServer(demo.ListenBrainz(pictureDay))
	t.Cleanup(lb.Close)
	return srv, lb, func(change func(*config.Config)) app.Options {
		cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
		c := config.Config{Libraries: []config.Library{{Name: "Navidrome", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token}}, ListenBrainz: demo.User}
		if change != nil {
			change(&c)
		}
		o := app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml"), CacheDir: t.TempDir(), QueuePath: filepath.Join(t.TempDir(), "queue.json"),
			Look: look, Covers: "pictures", Terminal: &terminal{}, ListenBrainz: listenbrainz.At(lb.URL, lb.URL, "test"), CheckEvery: 50 * time.Millisecond, Now: pictureDay}
		if err := config.Save(o.ConfigPath, c); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(beside(o, "reactions.json"), []byte(`{"Wishes":[{"Artist":"Marit Solbakk","Album":"Fjordlys"},{"Artist":"Echo Carpentry","Album":"Joinery"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(beside(o, "stations.json"), []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		return o
	}
}

// shots goes through idelia with the invented library.
func shots(t *testing.T, look theme.Terminal) []shot {
	srv, lb, options := invented(t, look)
	var out []shot
	take := func(s *screen, name, cover string) { out = append(out, shot{name, s.still(), cover}) }

	s := startHome(t, 100, 26, options(nil))
	s.sees("Rediscover", "This week", "Saltmarsh Choir")
	take(s, "home", "")
	s.press("2")
	s.sees("Slow Cartography")
	s.press("/", "lanterns", "enter")
	s.sees("1 of 16 albums", "Undertow")
	s.press("enter")
	s.sees("Playing")
	s.press("space")
	s.sees("Paused")
	s.press("esc")
	s.sees("The Long Orchard")
	take(s, "albums", "")
	s.size(100, 30)
	s.press("6")
	s.press("[", "[")
	s.sees("0:00")
	for range 6 {
		s.press("]")
	}
	s.until("never got to a minute", func(f string) bool { return strings.Contains(f, "0:59 ━") || strings.Contains(f, "1:00 ━") })
	take(s, "queue", "lanterns")
	s.press("tab")
	s.sees("The water and the sky")
	take(s, "playing", "lanterns")
	s.size(100, 26)
	s.press("4")
	s.sees("Late trains")
	take(s, "playlists", "")
	s.press("7")
	s.size(100, 32)
	s.sees("New artists")
	s.press("s")
	s.sees("Settings")
	take(s, "settings", "")

	first := startHome(t, 100, 26, app.Options{ConfigPath: filepath.Join(t.TempDir(), "none.yaml"), Look: look})
	first.sees("Where is your music?")
	take(first, "setup", "")

	h := &aServer{t: t, lb: lb.URL, srv: srv, now: pictureDay(), dir: filepath.Join(t.TempDir(), "server"), hour: time.Hour}
	c := mustLoad(t, options(nil).ConfigPath)
	if err := config.Save(filepath.Join(h.dir, "config.yaml"), c); err != nil {
		t.Fatal(err)
	}
	h.run(t)
	o := options(func(c *config.Config) { c.Server = h.access(t) })
	o.CheckEvery = time.Second // it says when it asks the server
	m := startHome(t, 100, 32, o)
	r := h.robot(t)
	m.press("7")
	m.sees("New artists", "Fjordlys")
	m.press("g")
	m.sees("This week")
	w := r.wants("the week and wishes", func(w wanted) bool { return len(w.Tracks) > 20 && len(w.Wishes) > 1 })
	r.says(
		map[string]string{"artist": w.Tracks[0].Artist, "title": w.Tracks[0].Title, "state": "downloading"},
		map[string]string{"artist": w.Tracks[2].Artist, "title": w.Tracks[2].Title, "state": "not-found", "why": "only in poor quality"},
		map[string]string{"artist": "Marit Solbakk", "album": "Fjordlys", "state": "downloading"})
	m.sees("downloading · ", "not found · ", "week of 15 June")
	take(m, "plugin", "")
	m.toServer()
	m.sees("Pair another device")
	take(m, "server", "")

	b := openPageAs(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL, look, 100, 26)
	b.sees("Sign in with")
	take(b, "web", "")
	return out
}

// packed is a cover in a picture: each version of Go may pack it differently.
var packed = regexp.MustCompile(`base64,[^"]*`)

// TestPictures compares the pictures in the docs with the program. After a
// change that should be seen, "make pictures" draws them again.
func TestPictures(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var dark, light []shot
	t.Run("screens", func(t *testing.T) {
		for _, x := range []struct {
			dark bool
			to   *[]shot
		}{{true, &dark}, {false, &light}} {
			t.Run(fmt.Sprint("dark ", x.dark), func(t *testing.T) {
				t.Parallel()
				*x.to = shots(t, theme.Terminal{Dark: x.dark, Colours: colorprofile.TrueColor})
			})
		}
	})
	if t.Failed() {
		return
	}
	const dir = "../../docs/assets/screens"
	write := os.Getenv("IDELIA_PICTURES") == "write"
	lights := map[string]string{} // the light colour for each dark one
	for i, d := range dark {
		if os.Getenv("IDELIA_TEXT") != "" {
			fmt.Printf("===== %s\n%s\n", d.name, regexp.MustCompile(holder+`\pM*`).ReplaceAllString(ansi.Strip(d.drawn), "#"))
		}
		f := frame{dark: grid(d.drawn), light: grid(light[i].drawn), cover: d.cover}
		now, err := drawSVG(f)
		if err != nil {
			t.Errorf("%s: %v", d.name, err)
			continue
		}
		for y, row := range f.dark {
			for x, c := range row {
				lights[c.pen.fg], lights[c.pen.bg] = f.light[y][x].pen.fg, f.light[y][x].pen.bg
			}
		}
		path := filepath.Join(dir, d.name+".svg")
		if write {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, now, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if is, err := os.ReadFile(path); err != nil || !bytes.Equal(packed.ReplaceAll(is, nil), packed.ReplaceAll(now, nil)) {
			t.Errorf("the picture %s doesn't show this screen any more; \"make pictures\" draws it again:\n%s", path, ansi.Strip(d.drawn))
		}
	}
	if !write {
		return // recordings have times and shuffled tracks in them, so they can't be compared
	}
	for _, r := range recordings {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			_, _, options := invented(t, theme.Terminal{})
			o := options(nil)
			o.Look = theme.Terminal{Dark: true, Colours: colorprofile.TrueColor}
			c := &camera{screen: startHome(t, 100, 28, o)}
			r.play(c)
			for i := range c.frames {
				f := &c.frames[i]
				for _, row := range f.dark {
					other := make([]cell, len(row))
					for x, one := range row {
						for _, colour := range []*string{&one.pen.fg, &one.pen.bg} {
							to, ok := lights[*colour]
							if !ok && !strings.HasPrefix(one.text, holder) {
								t.Fatalf("no light colour for %s", *colour)
							}
							*colour = to
						}
						other[x] = one
					}
					f.light = append(f.light, other)
				}
			}
			now, err := drawSVG(c.frames...)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, r.name+".svg"), now, 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// camera makes the frames of a recording.
type camera struct {
	*screen
	frames []frame
}

// shoot shows the screen as it is now for some time.
func (c *camera) shoot(hold time.Duration) {
	c.t.Helper()
	f := frame{dark: grid(c.drawn()), hold: hold}
	text := ansi.Strip(c.drawn())
	for album, id := range demo.Albums() {
		if strings.Contains(text, "│ "+album+" · ") {
			f.cover = id
			if !strings.Contains(text, holder) {
				c.t.Errorf("the cover of %s isn't there yet", album)
			}
		}
	}
	c.frames = append(c.frames, f)
}

// does presses a key, waits until the screen has changed, and shows that.
func (c *camera) does(key string, hold time.Duration) {
	c.t.Helper()
	before := c.drawn()
	c.press(key)
	c.until("nothing happened after "+key, func(string) bool { return c.drawn() != before })
	time.Sleep(400 * time.Millisecond) // for what comes a moment later, such as covers
	c.shoot(hold)
}

// plays shows a track that plays, for some seconds.
func (c *camera) plays(seconds int) {
	for range seconds {
		before := c.drawn()
		c.until("it doesn't play", func(string) bool { return c.drawn() != before })
		c.shoot(time.Second)
	}
}

const moment = 110 * time.Millisecond // between two keys

var recordings = []struct {
	name string
	play func(*camera)
}{
	{"play", func(c *camera) { // from Home to the lyrics
		c.sees("Rediscover", "This week", "Saltmarsh Choir")
		c.shoot(1800 * time.Millisecond)
		c.does("2", 1200*time.Millisecond)
		c.sees("Slow Cartography")
		c.does("/", 500*time.Millisecond)
		for _, k := range "lanter" {
			c.does(string(k), moment)
		}
		c.does("n", 700*time.Millisecond)
		c.does("enter", 800*time.Millisecond)
		c.does("enter", 300*time.Millisecond)
		c.sees("Playing")
		c.plays(1)
		c.does("6", 1200*time.Millisecond)
		c.plays(1)
		c.does("tab", 1000*time.Millisecond)
		for range 2 {
			c.does("]", 600*time.Millisecond)
		}
		c.plays(3)
	}},
	{"radio", func(c *camera) { // everything shuffled, then a radio
		c.press("2")
		c.sees("Slow Cartography")
		c.press("/", "slow", "enter")
		c.sees("1 of 16 albums", "Folded Twice")
		c.press("esc")
		c.sees("The Long Orchard")
		c.shoot(1500 * time.Millisecond)
		c.does("R", 500*time.Millisecond)
		c.sees("Playing")
		c.plays(1)
		c.does("6", 1500*time.Millisecond)
		c.plays(1)
		for range 3 {
			c.does("n", 900*time.Millisecond)
		}
		c.plays(2)
	}},
	{"discover", func(c *camera) { // new music, onto the wishlist
		c.sees("Rediscover", "This week", "Saltmarsh Choir")
		c.shoot(1500 * time.Millisecond)
		c.press("7")
		c.sees("New artists")
		c.press("g")
		c.sees("This week")
		c.shoot(1500 * time.Millisecond)
		for range 2 {
			c.does("down", 250*time.Millisecond)
		}
		c.does("down", 900*time.Millisecond)
		c.does("i", 2200*time.Millisecond)
		c.does("esc", 500*time.Millisecond)
		c.does("w", 2000*time.Millisecond)
		c.does("G", 2200*time.Millisecond)
	}},
}
