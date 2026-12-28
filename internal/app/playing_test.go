package app_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

// terminal keeps what pictures were written to it.
type terminal struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *terminal) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(b)
}

func (w *terminal) got() string { w.mu.Lock(); defer w.mu.Unlock(); return w.b.String() }

func coverPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 60, 60))
	for i := range 60 * 60 {
		img.Set(i%60, i/60, color.RGBA{uint8(i % 60 * 4), 80, 200, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const holder = "\U0010EEEE"

func (s *screen) size(w, h int) {
	s.prog.Send(tea.WindowSizeMsg{Width: w, Height: h})
}

func TestCoarseCovers(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "a", Title: "With", Artist: "Ann", Year: 1999, Tracks: []string{"One", "Two"}, Cover: coverPNG(t)},
		subsonictest.Album{ID: "b", Title: "Without", Artist: "Bee", Tracks: []string{"Three"}},
		subsonictest.Album{ID: "c", Title: "Broken", Artist: "Cee", Tracks: []string{"Four"}, Cover: []byte("\x89PNG\r\n\x1a\nrubbish")})
	o := withServer(t, srv)
	o.Covers = "coarse"
	s := start(t, 120, 30, o)
	s.sees("3 albums", "Two")
	s.press("enter")
	s.sees("Playing · 1 of 2")
	s.press("6")
	blocks := func(n int) {
		t.Helper()
		s.until("the cover isn't there", func(f string) bool { return strings.Count(f, "▀") == n })
	}
	// 30 rows, without header, two last rows, border, and names.
	blocks(19 * 38)
	s.sees("With · 1999 · track 1 of 2", "▸ One", "Far MP3")
	s.size(80, 24)
	blocks(10 * 5)
	s.sees("With · 1999 · track 1 of 2", "▸ One", " Two", "Queue · 2 tracks")
	s.size(60, 16)
	blocks(10 * 5)
	s.size(120, 30)
	blocks(19 * 38)
	// The others leave the room empty.
	s.press("2", "down", "enter", "6")
	s.sees("Without · track 1 of 1", "no cover")
	blocks(0)
	s.press("2", "down", "enter", "6")
	s.sees("Broken · track 1 of 1", "no cover")
	// The settings say why the choice there doesn't count.
	s.press("s", "down", "down", "down", "down", "down", "down")
	s.sees("Covers:", "‹ Automatic ›", "IDELIA_COVERS says coarse")
	s.press("left")
	s.sees("‹ Off ›")
}

func TestRealPictures(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "a", Title: "With", Artist: "Ann", Tracks: []string{"One"}, Cover: coverPNG(t)},
		subsonictest.Album{ID: "b", Title: "Also", Artist: "Bee", Tracks: []string{"Two"}, Cover: coverPNG(t)})
	o, term := withServer(t, srv), &terminal{}
	o.Covers, o.Terminal = "pictures", term
	s := start(t, 120, 30, o)
	s.sees("2 albums", "One")
	s.press("enter")
	s.sees("Playing · 1 of 1")
	if term.got() != "" {
		t.Error("a picture before it is needed")
	}
	holders := func(n int) {
		t.Helper()
		s.until("the picture isn't there", func(f string) bool { return strings.Count(f, holder) == n })
	}
	s.press("6")
	holders(19 * 38)
	if g := term.got(); strings.Count(g, "a=t") != 1 || !strings.HasSuffix(g, "c=38,r=19,q=2\x1b\\") {
		t.Errorf("%q", g[max(len(g)-200, 0):])
	}
	// Another size needs no new picture.
	s.size(80, 24)
	holders(10 * 5)
	if g := term.got(); strings.Count(g, "a=t") != 1 || !strings.HasSuffix(g, "c=10,r=5,q=2\x1b\\") {
		t.Errorf("%q", g[max(len(g)-200, 0):])
	}
	// A new album's picture takes the place of the old one.
	s.press("2", "down", "enter", "6")
	s.sees("Also")
	s.until("no second picture", func(string) bool { return strings.Count(term.got(), "a=t") == 2 })
	holders(10 * 5)
	if g := term.got(); strings.Count(g, "a=t") != 2 || strings.Count(g, "a=d") != 1 || strings.Index(g, "a=d") > strings.LastIndex(g, "a=t") {
		t.Errorf("%d pictures, %d removed", strings.Count(g, "a=t"), strings.Count(g, "a=d"))
	}
	s.press("q")
	for range 200 {
		if strings.Count(term.got(), "a=d") == 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the picture stays after the end")
}

func TestSlowCover(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "With", Artist: "Ann", Tracks: []string{"One", "Two", "Three"}, Cover: coverPNG(t)})
	release := srv.Hold("al-a")
	o := withServer(t, srv)
	o.Covers = "coarse"
	s := start(t, 100, 24, o)
	s.sees("Three")
	s.press("enter", "6")
	s.sees("Playing · 1 of 3", "▸ One")
	time.Sleep(300 * time.Millisecond) // it is asked for by now
	s.press("n")
	s.sees("Playing · 2 of 3", "▸ Two")
	s.press("G", "x")
	s.sees("2 tracks")
	s.loses("▀")
	release()
	s.sees("▀")
}

// Every screen of this kind is exactly as large as the window.
func TestPlayingFits(t *testing.T) {
	t.Parallel()
	srv := subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "With a rather long title that has no room", Artist: "Ann and her many friends", Tracks: []string{"One", "Two", "Three"}, Cover: coverPNG(t)})
	for _, way := range []string{"coarse", "off"} {
		o := withServer(t, srv)
		o.Covers = way
		s := start(t, 120, 30, o)
		s.sees("Three")
		s.press("a", "6")
		s.sees("added to Up next")
		for _, w := range []int{60, 80, 99, 100, 101, 140, 200, 240} {
			for _, h := range []int{16, 17, 24, 40, 70} {
				s.size(w, h)
				s.until("the size", func(f string) bool {
					ls := strings.Split(f, "\n")
					return len(ls) == h && len([]rune(ls[3])) == w
				})
				if f := s.now(); !strings.Contains(f, "▹ One") || !strings.Contains(f, "space play") {
					t.Errorf("%s, %d by %d:\n%s", way, w, h, f)
				}
			}
		}
	}
}
