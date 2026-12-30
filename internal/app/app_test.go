package app_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// screen runs the program and keeps what it shows.
type screen struct {
	t    *testing.T
	prog *tea.Program
	w, h int
	quit func() // like the q key; the cleanup does it if the test doesn't

	mu    sync.Mutex
	frame string
	raw   string // the same with colours
	bad   string // the first frame that didn't fit
}

type model struct {
	tea.Model
	s *screen
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	in, cmd := m.Model.Update(msg)
	m.Model = in
	raw := in.View().Content
	f := ansi.Strip(raw)
	m.s.mu.Lock()
	defer m.s.mu.Unlock()
	if z, ok := msg.(tea.WindowSizeMsg); ok {
		m.s.w, m.s.h = z.Width, z.Height
	}
	m.s.frame, m.s.raw = f, raw
	if f != "" && m.s.bad == "" && (lipgloss.Height(f) > m.s.h || lipgloss.Width(f) > m.s.w) {
		m.s.bad = f
	}
	return m, cmd
}

// start runs the program and goes to the albums, once there is a library.
func start(t *testing.T, w, h int, o app.Options) *screen {
	t.Helper()
	s := startHome(t, w, h, o)
	if _, err := os.Stat(o.ConfigPath); err == nil {
		s.press("2")
	}
	return s
}

func startHome(t *testing.T, w, h int, o app.Options) *screen {
	t.Helper()
	o.Static, o.MPVArgs = true, []string{"--ao=null"}
	if o.CacheDir == "" {
		o.CacheDir = t.TempDir()
	}
	if o.QueuePath == "" {
		o.QueuePath = filepath.Join(t.TempDir(), "queue.json")
	}
	a, end, err := app.New(o)
	if err != nil {
		t.Fatal(err)
	}
	s := &screen{t: t, w: w, h: h}
	s.prog = tea.NewProgram(model{a, s}, tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithWindowSize(w, h))
	done := make(chan struct{})
	go func() { _, _ = s.prog.Run(); close(done) }()
	s.quit = sync.OnceFunc(func() {
		s.prog.Quit()
		<-done
		end()
	})
	t.Cleanup(func() {
		s.quit()
		if s.bad != "" {
			t.Errorf("larger than %dx%d:\n%s", w, h, s.bad)
		}
	})
	return s
}

func (s *screen) now() string { s.mu.Lock(); defer s.mu.Unlock(); return s.frame }

// drawn returns the screen with its colours.
func (s *screen) drawn() string { s.mu.Lock(); defer s.mu.Unlock(); return s.raw }

func (s *screen) until(what string, ok func(string) bool) {
	s.t.Helper()
	for end := time.Now().Add(8 * time.Second); !ok(s.now()); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatalf("%s; the screen:\n%s", what, s.now())
		}
	}
}

func (s *screen) sees(texts ...string) {
	s.t.Helper()
	for _, x := range texts {
		s.until(fmt.Sprintf("never saw %q", x), func(f string) bool { return strings.Contains(f, x) })
	}
}

var clock = regexp.MustCompile(`\b0:(\d\d) ━`)

// runs waits until a track is at a second or after it: on a slow machine that
// second may be over before anyone looks.
func (s *screen) runs(second int) {
	s.t.Helper()
	s.until(fmt.Sprintf("never got to second %d", second), func(f string) bool {
		m := clock.FindStringSubmatch(f)
		if m == nil {
			return false
		}
		at, _ := strconv.Atoi(m[1])
		return at >= second
	})
}

func (s *screen) loses(text string) {
	s.t.Helper()
	s.until(fmt.Sprintf("%q stays", text), func(f string) bool { return !strings.Contains(f, text) })
}

var keys = map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "down": tea.KeyDown, "tab": tea.KeyTab, "right": tea.KeyRight, "up": tea.KeyUp, "backspace": tea.KeyBackspace, "space": tea.KeySpace}

func (s *screen) press(names ...string) {
	for _, n := range names {
		if k, ok := keys[n]; ok {
			m := tea.KeyPressMsg{Code: k}
			if n == "space" {
				m.Text = " "
			}
			s.prog.Send(m)
			continue
		}
		s.prog.Send(tea.KeyPressMsg{Code: []rune(n)[0], Text: n})
	}
}

func needMPV(t *testing.T) {
	if _, err := exec.LookPath("mpv"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("mpv is not installed")
		}
		t.Skip("mpv is not installed")
	}
}

func server(t *testing.T, length time.Duration) *subsonictest.Server {
	return subsonictest.New(t, length,
		subsonictest.Album{ID: "a1", Title: "First Light", Artist: "The Examples", Year: 1999, Tracks: []string{"Dawn", "Noon", "Dusk"}},
		subsonictest.Album{ID: "a2", Title: "Élan", Artist: "Zed", Year: 2004, Tracks: []string{"Only One"}})
}

// signIn goes through the first start.
func signIn(s *screen, address string) {
	s.t.Helper()
	s.sees("Where is your music?")
	s.press("enter", address, "enter", subsonictest.User, "enter", subsonictest.Password, "enter")
	s.sees("─ Home ")
	s.press("2")
}

func TestFromFirstStartToMusic(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := server(t, time.Minute)
	path := filepath.Join(t.TempDir(), "idelia", "config.yaml")
	s := start(t, 110, 30, app.Options{ConfigPath: path})

	// A wrong password first: the rest of what was typed stays.
	s.sees("Where is your music?")
	s.press("enter", srv.URL, "enter", subsonictest.User, "enter", "wrong", "enter")
	s.sees("refused the user name or password", srv.URL, subsonictest.User)
	s.loses("*****")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("saved before the sign-in worked")
	}
	s.press(subsonictest.Password, "enter")
	s.sees("─ Home ", "+ New station")
	s.press("2")
	s.sees("● Navidrome", "The Examples", "Élan", "2 albums", "Nothing playing")
	b, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(b), subsonictest.Password) {
		t.Errorf("config: %v\n%s", err, b)
	}

	// The album plays from its first track.
	s.sees("Dusk") // its tracks, once the cursor rests
	s.press("enter")
	s.sees("Playing", "1 of 3 · Navidrome MP3", "▸    1  Dawn", "pause")
	s.runs(1)
	s.press("space")
	s.sees("Paused")
	s.press("n")
	s.sees("Playing", "▸    2  Noon", "2 of 3")

	// Another album from a track, found with the filter.
	s.press("/", "elan")
	s.sees("1 of 2 albums", "Only One")
	s.press("enter", "right", "enter")
	s.sees("1 of 1 · Navidrome MP3", "▸    1  Only One")
	s.press("n")
	s.sees("Nothing playing")
}

func TestSecondStartAndServerTrouble(t *testing.T) {
	t.Parallel()
	srv := server(t, time.Minute)
	path := filepath.Join(t.TempDir(), "config.yaml")
	signIn(start(t, 80, 24, app.Options{ConfigPath: path}), srv.URL)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			break
		}
	}
	srv.SetDown(true)
	s := start(t, 80, 24, app.Options{ConfigPath: path, MPV: "no-such-mpv"})
	s.sees("502", "Press r to try again", "✕ Navidrome")
	srv.SetDown(false)
	s.press("r")
	s.sees("First Light", "● Navidrome")
	// Without mpv everything but playing works. This screen is too narrow
	// for both lists.
	s.press("enter")
	s.sees("idelia needs mpv")
	s.press("right")
	s.sees("Dusk", "First Light · Navidrome MP3 · 1999 · 3 tracks, 3:00")
	s.press("esc")
	s.sees("Élan")
}

func TestLostTrackIsSkipped(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := server(t, time.Second)
	srv.Lose("a1-2")
	s := start(t, 110, 30, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	signIn(s, srv.URL)
	s.sees("First Light")
	s.press("enter")
	s.sees(`Can't play "Noon"`, "3 of 3")
	if f := s.now(); strings.Contains(f, "/rest/") {
		t.Errorf("shows the address:\n%s", f)
	}
	s.sees("Nothing playing")
}

func TestLargeLibraryAndSizes(t *testing.T) {
	t.Parallel()
	var as []subsonictest.Album
	for i := range 2000 {
		as = append(as, subsonictest.Album{ID: fmt.Sprint(i), Title: fmt.Sprintf("Album %04d 長い名前のアルバム", i), Artist: fmt.Sprintf("Artist %03d", i/4), Tracks: []string{"x"}})
	}
	srv := subsonictest.New(t, time.Second, as...)
	s := start(t, 120, 40, app.Options{ConfigPath: filepath.Join(t.TempDir(), "c.yaml")})
	signIn(s, srv.URL)
	s.sees("2000 albums")
	s.press("G")
	s.sees("Album 1999")
	s.press("/", "1234")
	s.sees("Album 1234")
	s.press("esc")
	for _, size := range [][2]int{{60, 20}, {90, 12}, {200, 50}} {
		s.prog.Send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		s.until("wrong size", func(f string) bool { return lipgloss.Width(f) == size[0] && lipgloss.Height(f) == size[1] })
	}
	if n := len(srv.Requests("getAlbum")); n > 8 {
		t.Errorf("%d requests for tracks", n)
	}
}
