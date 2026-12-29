package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

// cells writes a drawn screen in a form that doesn't depend on how the codes
// for its colours are written: a line for each piece of text of one style,
// with its row, its column, and what differs from plain text.
func cells(drawn string) string {
	var out strings.Builder
	for y, line := range strings.Split(drawn, "\n") {
		var style, last pen
		x, from, text := 0, 0, ""
		flush := func() {
			if text != "" {
				fmt.Fprintf(&out, "%d:%d%s |%s|\n", y+1, from+1, last, text)
			}
			from, text = x, ""
		}
		for state := byte(0); line != ""; {
			seq, w, n, next := ansi.DecodeSequence(line, state, nil)
			state, line = next, line[n:]
			if w == 0 {
				if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
					style.set(seq[2 : len(seq)-1])
				} else {
					text += seq
				}
				continue
			}
			look := style
			if strings.TrimSpace(seq) == "" && !look.reverse && !look.underline { // only the background shows
				look = pen{bg: look.bg}
			}
			if look != last {
				flush()
				last = look
			}
			text += seq
			x += w
		}
		flush()
	}
	return out.String()
}

// pen is how a piece of text looks.
type pen struct {
	fg, bg                                                 string
	bold, faint, italic, underline, blink, reverse, strike bool
}

func (p pen) String() string {
	s := ""
	if p.fg != "" {
		s += " text " + p.fg
	}
	if p.bg != "" {
		s += " on " + p.bg
	}
	for _, x := range []struct {
		on   bool
		name string
	}{{p.bold, "bold"}, {p.faint, "faint"}, {p.italic, "italic"}, {p.underline, "underlined"}, {p.blink, "blinking"}, {p.reverse, "reversed"}, {p.strike, "struck"}} {
		if x.on {
			s += " " + x.name
		}
	}
	return s
}

func (p *pen) set(codes string) {
	cs := strings.FieldsFunc(codes, func(r rune) bool { return r == ';' || r == ':' })
	if len(cs) == 0 {
		cs = []string{"0"}
	}
	for i := 0; i < len(cs); i++ {
		c, _ := strconv.Atoi(cs[i])
		colour := func() string {
			if i+4 < len(cs) && cs[i+1] == "2" {
				i += 4
				return "#" + hex2(cs[i-2]) + hex2(cs[i-1]) + hex2(cs[i])
			}
			if i+2 < len(cs) && cs[i+1] == "5" {
				i += 2
				return cs[i]
			}
			return "?"
		}
		switch {
		case c == 0:
			*p = pen{}
		case c == 1:
			p.bold = true
		case c == 2:
			p.faint = true
		case c == 3:
			p.italic = true
		case c == 4:
			p.underline = true
		case c == 5:
			p.blink = true
		case c == 7:
			p.reverse = true
		case c == 9:
			p.strike = true
		case c == 22:
			p.bold, p.faint = false, false
		case c == 23:
			p.italic = false
		case c == 24:
			p.underline = false
		case c == 25:
			p.blink = false
		case c == 27:
			p.reverse = false
		case c == 29:
			p.strike = false
		case c == 38:
			p.fg = colour()
		case c == 39:
			p.fg = ""
		case c == 48:
			p.bg = colour()
		case c == 49:
			p.bg = ""
		case c >= 30 && c <= 37:
			p.fg = strconv.Itoa(c - 30)
		case c >= 40 && c <= 47:
			p.bg = strconv.Itoa(c - 40)
		case c >= 90 && c <= 97:
			p.fg = strconv.Itoa(c - 82)
		case c >= 100 && c <= 107:
			p.bg = strconv.Itoa(c - 92)
		}
	}
}

func hex2(s string) string { n, _ := strconv.Atoi(s); return fmt.Sprintf("%02x", n) }

func TestCells(t *testing.T) {
	one := cells("\x1b[1;38;2;255;0;16mAb\x1b[0m c\n\x1b[7mé\x1b[27m日\x1b[48;5;7m  \x1b[m")
	want := "1:1 text #ff0010 bold |Ab|\n1:3 | c|\n2:1 reversed |é|\n2:2 |日|\n2:4 on 7 |  |\n"
	if one != want {
		t.Errorf("got\n%swant\n%s", one, want)
	}
	// The same picture in other codes, and one with another colour.
	if two := cells("\x1b[1m\x1b[38:2:255:0:16mA\x1b[0m\x1b[1;38;2;255;0;16mb\x1b[22;39m c\n\x1b[7mé\x1b[0m日\x1b[47m \x1b[0m\x1b[47m \x1b[0m"); two != want {
		t.Errorf("got\n%swant\n%s", two, want)
	}
	if cells("\x1b[38;2;255;0;17mA") == cells("\x1b[38;2;255;0;16mA") {
		t.Error("another colour isn't seen")
	}
}

// TestRecord writes the main screens to files, to compare them after a change
// that shouldn't be seen, such as another version of Bubble Tea:
//
//	IDELIA_RECORD=/tmp/before go test -run 'TestRecord$' ./internal/app
//	IDELIA_RECORD=/tmp/after go test -run 'TestRecord$' ./internal/app
//	diff -r /tmp/before /tmp/after
//
// With IDELIA_BACKGROUND=light it is for a light terminal.
func TestRecord(t *testing.T) {
	dir := os.Getenv("IDELIA_RECORD")
	if dir == "" {
		t.Skip("only on request")
	}
	needMPV(t)
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(os.Getenv("IDELIA_BACKGROUND") != "light")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	port := regexp.MustCompile(`127\.0\.0\.1:\d+`)
	record := func(t *testing.T, s *screen, name string) {
		t.Helper()
		var is string
		for same := 0; same < 20; time.Sleep(10 * time.Millisecond) { // until nothing moves
			if now := s.drawn(); now == is {
				same++
			} else {
				is, same = now, 0
			}
		}
		is = port.ReplaceAllString(is, "127.0.0.1:PORT")
		if err := os.WriteFile(filepath.Join(dir, name), []byte(cells(is)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv := wideServer(t)
	begin := func(t *testing.T, w, h int, name string) *screen {
		o := withServer(t, srv)
		o.Covers = "coarse"
		c, err := config.Load(o.ConfigPath)
		if err != nil {
			t.Fatal(err)
		}
		c.Theme = name
		if err := config.Save(o.ConfigPath, c); err != nil {
			t.Fatal(err)
		}
		s := start(t, w, h, o)
		s.sees("Artist 00 album 0")
		return s
	}
	for _, size := range [][2]int{{80, 24}, {120, 30}, {200, 50}} {
		w, h := size[0], size[1]
		t.Run(strconv.Itoa(w), func(t *testing.T) {
			t.Parallel()
			at := func(name string) string { return fmt.Sprintf("%d %s", w, name) }
			s := begin(t, w, h, "")
			record(t, s, at("albums, nothing playing"))
			s.press("enter")
			s.sees("Playing")
			s.press("space")
			s.sees("Paused")
			s.press("[", "[")
			s.sees("0:00")
			for _, k := range []string{"1", "2", "3", "4", "6", "7"} {
				s.press(k)
				record(t, s, at("screen "+k))
				s.press(".")
				record(t, s, at("screen "+k+", menu"))
				s.press("esc")
			}
			s.press("2", "m", "down", "m")
			record(t, s, at("marked"))
			s.press("esc", "/")
			for _, r := range "le 07" {
				if r == ' ' {
					s.press("space")
				} else {
					s.press(string(r))
				}
			}
			record(t, s, at("filter"))
			s.press("esc", "esc", "5")
			for _, r := range "song" {
				s.press(string(r))
			}
			s.press("enter")
			record(t, s, at("search"))
			s.press("esc", "esc", "s")
			record(t, s, at("settings"))
			s.press("esc", "?")
			record(t, s, at("help"))

			o := withServer(t, srv)
			o.ConfigPath = filepath.Join(t.TempDir(), "none.yaml")
			first := startHome(t, w, h, o)
			first.sees("Where is your music?")
			first.press("enter", "music.example.com", "enter", "enter")
			record(t, first, at("first start"))
		})
	}
	for _, name := range theme.Names() {
		t.Run("theme "+name, func(t *testing.T) {
			t.Parallel()
			s := begin(t, 170, 30, name)
			s.press("6")
			record(t, s, "theme "+name)
			s.press("2", ".")
			record(t, s, "theme "+name+", menu")
		})
	}
}
