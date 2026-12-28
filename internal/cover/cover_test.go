package cover

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func halves(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{255, 0, 0, 255}
			if y >= h/2 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestDecode(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, halves(1000, 500)); err != nil {
		t.Fatal(err)
	}
	img, err := Decode(b.Bytes())
	if err != nil || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 320 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	for _, bad := range [][]byte{nil, []byte("<html>"), b.Bytes()[:200]} {
		if _, err := Decode(bad); err == nil {
			t.Errorf("read %d bytes", len(bad))
		}
	}
	// A small file that claims to be huge.
	huge := bytes.Clone(b.Bytes())
	copy(huge[16:24], []byte{0, 1, 0, 0, 0, 1, 0, 0})
	if _, err := Decode(huge); err == nil {
		t.Error("read a huge one")
	}
}

func TestBlocks(t *testing.T) {
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(was)
	for _, c := range []struct{ w, h, pw, ph int }{{20, 10, 100, 100}, {20, 10, 200, 100}, {20, 10, 30, 300}, {1, 1, 500, 500}, {7, 3, 1, 1}, {12, 6, 999, 1}} {
		s := Blocks(halves(c.pw, c.ph), c.w, c.h)
		ls := strings.Split(s, "\n")
		if len(ls) != c.h {
			t.Fatalf("%v: %d lines", c, len(ls))
		}
		for _, l := range ls {
			if ansi.StringWidth(l) != c.w {
				t.Errorf("%v: %d columns", c, ansi.StringWidth(l))
			}
		}
	}
	ls := strings.Split(Blocks(halves(100, 100), 20, 10), "\n")
	if !strings.Contains(ls[0], "38;2;255;0;0") || !strings.Contains(ls[9], "38;2;0;0;255") {
		t.Errorf("%q\n%q", ls[0], ls[9])
	}
	if Blocks(halves(9, 9), 0, 5) != "" {
		t.Error("drew without room")
	}
}

func TestBest(t *testing.T) {
	for _, c := range []struct {
		env     string
		colours termenv.Profile
		want    Way
	}{
		{"TERM=xterm-ghostty TERM_PROGRAM=ghostty", termenv.TrueColor, Pictures},
		{"TERM=xterm-kitty", termenv.TrueColor, Pictures},
		{"TERM=tmux-256color TMUX=x TERM_PROGRAM=tmux", termenv.TrueColor, Coarse},
		{"TERM=xterm-ghostty TMUX=x", termenv.TrueColor, Coarse},
		{"TERM=xterm-256color TERM_PROGRAM=Apple_Terminal", termenv.ANSI256, Coarse},
		{"TERM=xterm-256color TERM_PROGRAM=vscode", termenv.TrueColor, Coarse},
		{"TERM=xterm", termenv.ANSI, Off},
		{"TERM=dumb", termenv.Ascii, Off},
	} {
		get := func(k string) string {
			for _, f := range strings.Fields(c.env) {
				if n, v, _ := strings.Cut(f, "="); n == k {
					return v
				}
			}
			return ""
		}
		if got := Best(get, c.colours); got != c.want {
			t.Errorf("%s: %q, want %q", c.env, got, c.want)
		}
	}
	for s, want := range map[string]Way{"auto": Auto, " Coarse ": Coarse, "off": Off, "pictures": Pictures} {
		if w, ok := Parse(s); !ok || w != want {
			t.Errorf("%q is %q", s, w)
		}
	}
	if w, ok := Parse("nonsense"); ok || w != Auto {
		t.Error("read nonsense")
	}
}

func TestPictures(t *testing.T) {
	const id = 0x12abcd
	noise := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for i := range noise.Pix {
		noise.Pix[i] = byte(i*i>>3 | 3)
	}
	s, err := Send(noise, id)
	if err != nil {
		t.Fatal(err)
	}
	var data string
	parts := strings.Split(strings.TrimSuffix(s, "\x1b\\"), "\x1b\\")
	for i, p := range parts {
		head, d, _ := strings.Cut(strings.TrimPrefix(p, "\x1b_G"), ";")
		if last := i == len(parts)-1; strings.Contains(head, "m=1") == last || !strings.Contains(head, "q=2") || len(d) > 4096 || !last && len(d)%4 != 0 {
			t.Errorf("part %d of %d: %s with %d", i, len(parts), head, len(d))
		}
		data += d
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(parts) < 2 {
		t.Fatalf("%d parts, %v", len(parts), err)
	}
	if got, err := png.Decode(bytes.NewReader(b)); err != nil || got.Bounds().Dx() != 200 {
		t.Error(err)
	}
	// Whatever draws the screen has to see one column for each character,
	// also after cutting.
	for _, l := range strings.Split(Text(id, 30, 15), "\n") {
		if ansi.StringWidth(l) != 30 || lipgloss.Width(l) != 30 || !strings.HasPrefix(l, "\x1b[38;2;18;171;205m") {
			t.Fatalf("%d columns: %q", ansi.StringWidth(l), l)
		}
		if cut := ansi.Truncate(l, 10, ""); ansi.StringWidth(cut) != 10 || strings.Count(cut, string(placeholder)) != 10 {
			t.Errorf("cut to %d", ansi.StringWidth(cut))
		}
	}
	if n := strings.Count(Text(id, 9999, 1), string(placeholder)); n != MaxCells {
		t.Error(n)
	}
}

func TestTrial(t *testing.T) {
	var b strings.Builder
	if err := Trial(&b, func(k string) string { return map[string]string{"TERM": "xterm-kitty"}[k] }, termenv.TrueColor); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); !strings.Contains(s, "choose here: real pictures") || strings.Count(s, "▀") != 28*14 || strings.Count(s, string(placeholder)) != 28*14 {
		t.Errorf("%.300q", s)
	}
}
