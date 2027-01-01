package app_test

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/demo"
)

// cell is a character of a screen.
type cell struct {
	text string
	wide int // columns; 0 right of a wide one
	pen  pen
}

// Texts that differ from computer to computer, and what the pictures have
// instead.
var masks = []struct {
	is *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`http://127\.0\.0\.1:\d+`), "https://nas.home:8443"},
	{regexp.MustCompile(`127\.0\.0\.1:\d+`), "nas.home:8443"},
	{regexp.MustCompile(`0:59 ━`), "1:00 ━"}, // mpv is there a moment earlier or later
}

// grid splits a drawn screen into its characters.
func grid(drawn string) [][]cell {
	var out [][]cell
	for line := range strings.SplitSeq(drawn, "\n") {
		var row []cell
		var style pen
		for state := byte(0); line != ""; {
			seq, w, n, next := ansi.DecodeSequence(line, state, nil)
			state, line = next, line[n:]
			if w == 0 {
				if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
					style.set(seq[2 : len(seq)-1])
				}
				continue
			}
			row = append(row, cell{seq, w, style})
			for range w - 1 {
				row = append(row, cell{})
			}
		}
		for _, m := range masks {
			text, at := "", []int{} // the cell of each byte
			for i, c := range row {
				text += c.text
				for range len(c.text) {
					at = append(at, i)
				}
			}
			for _, f := range m.is.FindAllStringIndex(text, -1) {
				from, to := at[f[0]], at[f[1]-1]+1
				with := []rune(fmt.Sprintf("%-*s", to-from, m.to))
				for i := from; i < to; i++ {
					row[i].text = string(with[i-from])
				}
			}
		}
		out = append(out, row)
	}
	return out
}

const (
	cellW, cellH = 9, 19
	margin       = 12
)

// lines are the characters that are drawn as shapes, in a cell of 9 by 19:
// fonts leave gaps between them.
var lines = map[string]string{
	"─": "M0 9.5h9", "│": "M4.5 0v19", "╭": "M4.5 19v-5q0-4.5 4.5-4.5", "╮": "M0 9.5q4.500 0 4.5 4.500v5",
	"╰": "M4.5 0v5q0 4.5 4.5 4.5", "╯": "M4.5 0v5q0 4.5-4.5 4.5",
	"├": "M4.5 0v19M4.500 9.5h4.5", "┤": "M4.5 0v19M4.5 9.5h-4.5", "┬": "M0 9.5h9M4.5 9.5v9.500", "┴": "M0 9.5h9M4.5 9.5v-9.5",
	"━": "M0 9.5h9", "┃": "M4.5 0v19",
}

// frame is a screen in a dark and in a light terminal, and for how long a
// recording shows it. cover is the album whose cover goes where the terminal
// would show a picture.
type frame struct {
	dark, light [][]cell
	cover       string
	hold        time.Duration
}

// drawSVG draws a screen, or a recording of several. The viewer's system
// chooses between dark and light, and whether anything moves.
func drawSVG(frames ...frame) ([]byte, error) {
	p := painter{classes: map[[2]string]string{}}
	ground, edge := p.class(darkBg, lightBg), p.class("#30363d", "#d0d7de")
	// Most rows stay the same from one frame to the next: each is there once,
	// with the frames that it is in.
	type span struct{ from, to int }
	parts, order := map[span]*strings.Builder{}, []span{}
	rows, columns := 0, 0
	var is []string
	var since []int
	end := func(y, at int) {
		if is[y] == "" {
			return
		}
		k := span{since[y], at}
		if parts[k] == nil {
			parts[k] = &strings.Builder{}
			order = append(order, k)
		}
		parts[k].WriteString(is[y])
	}
	for n, f := range frames {
		drawn, err := p.rows(f)
		if err != nil {
			return nil, fmt.Errorf("frame %d: %w", n+1, err)
		}
		rows, columns = max(rows, len(f.dark)), max(columns, len(f.dark[0]))
		for len(is) < len(drawn) {
			is, since = append(is, ""), append(since, n)
		}
		for y := range is {
			now := ""
			if y < len(drawn) {
				now = drawn[y]
			}
			if now != is[y] {
				end(y, n)
				is[y], since[y] = now, n
			}
		}
	}
	for y := range is {
		end(y, len(frames))
	}

	var b strings.Builder
	w, h := 2*margin+columns*cellW, 2*margin+rows*cellH
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">`+"\n<style>\n", w, h, w, h)
	b.WriteString("text{fill:currentColor;font:15px \"Cascadia Mono\",Menlo,Consolas,\"DejaVu Sans Mono\",monospace;white-space:pre}\nrect{fill:currentColor}\npath{stroke:currentColor;stroke-width:1.2;fill:none}\n.h{stroke-width:3.5}\n.b{font-weight:700}\n.i{font-style:italic}\n.u{text-decoration:underline}\n.m{text-anchor:middle}\n")
	for k := range 2 {
		if k == 1 {
			b.WriteString("@media (prefers-color-scheme:light){\n")
		}
		for i, c := range p.order {
			fmt.Fprintf(&b, ".c%d{color:%s}\n", i, c[k])
		}
	}
	b.WriteString("}\n")
	if len(frames) > 1 {
		at := []time.Duration{0}
		for _, f := range frames {
			at = append(at, at[len(at)-1]+f.hold)
		}
		all := at[len(frames)]
		percent := func(n int) float64 { return float64(at[n]) / float64(all) * 100 }
		fmt.Fprintf(&b, "g{visibility:hidden}\n.z{visibility:visible}\n@media (prefers-reduced-motion:no-preference){\ng{animation:%.2fs step-end infinite}\n", all.Seconds())
		for i, k := range order {
			if k.from == 0 && k.to == len(frames) {
				continue
			}
			fmt.Fprintf(&b, "#g%d{animation-name:k%d}\n@keyframes k%d{0%%{visibility:%s}", i, i, i, map[bool]string{true: "visible", false: "hidden"}[k.from == 0])
			if k.from > 0 {
				fmt.Fprintf(&b, "%.3f%%{visibility:visible}", percent(k.from))
			}
			if k.to < len(frames) {
				fmt.Fprintf(&b, "%.3f%%{visibility:hidden}", percent(k.to))
			}
			b.WriteString("}\n")
		}
		b.WriteString("}\n")
	}
	b.WriteString("</style>\n")
	fmt.Fprintf(&b, `<rect class="%s" width="%d" height="%d" rx="9"/><rect class="%s" x="1" y="1" width="%d" height="%d" rx="8"/>`+"\n", edge, w, h, ground, w-2, h-2)
	for i, k := range order {
		if len(frames) == 1 {
			b.WriteString(parts[k].String())
			continue
		}
		last := ""
		if k.to == len(frames) {
			last = ` class="z"`
		}
		fmt.Fprintf(&b, "<g id=\"g%d\"%s>\n%s</g>\n", i, last, parts[k])
	}
	b.WriteString("</svg>\n")
	return []byte(b.String()), nil
}

const darkFg, darkBg, lightFg, lightBg = "#e6edf3", "#0d1117", "#1f2328", "#ffffff"

// painter draws rows, with a class for each pair of colours.
type painter struct {
	classes map[[2]string]string
	order   [][2]string
}

func (p *painter) class(dark, light string) string {
	k := [2]string{dark, light}
	if p.classes[k] == "" {
		p.classes[k] = fmt.Sprintf("c%d", len(p.order))
		p.order = append(p.order, k)
	}
	return p.classes[k]
}

// colours returns the text and the background.
func (p pen) colours(fg, bg string) (string, string) {
	if p.fg != "" {
		fg = p.fg
	}
	if p.bg != "" {
		bg = p.bg
	}
	if p.reverse {
		fg, bg = bg, fg
	}
	return hexColour(fg), hexColour(bg)
}

// rows draws each row, and the cover as one more.
func (p *painter) rows(f frame) ([]string, error) {
	dark, light := f.dark, f.light
	if len(dark) != len(light) {
		return nil, fmt.Errorf("%d rows in dark, %d in light", len(dark), len(light))
	}
	ground := p.class(darkBg, lightBg)
	var out []string
	var hold image.Rectangle
	for y := range dark {
		if len(dark[y]) != len(light[y]) {
			return nil, fmt.Errorf("row %d has %d columns in dark, %d in light", y+1, len(dark[y]), len(light[y]))
		}
		type look struct {
			fg, bg, more string
		}
		looks := make([]look, len(dark[y]))
		for x, c := range dark[y] {
			l := light[y][x]
			fd, bd := c.pen.colours(darkFg, darkBg)
			fl, bl := l.pen.colours(lightFg, lightBg)
			if strings.HasPrefix(c.text, holder) && strings.HasPrefix(l.text, holder) { // its colour says which picture
				hold = hold.Union(image.Rect(x, y, x+1, y+1))
				fd, fl = darkBg, lightBg
			} else if c.text != l.text {
				return nil, fmt.Errorf("%q in dark and %q in light at %d:%d", c.text, l.text, y+1, x+1)
			}
			more := ""
			if c.pen.bold {
				more += " b"
			}
			if c.pen.italic {
				more += " i"
			}
			if c.pen.underline {
				more += " u"
			}
			looks[x] = look{p.class(fd, fl), p.class(bd, bl), more}
		}
		var b strings.Builder
		top := margin + y*cellH
		for x := 0; x < len(looks); { // backgrounds
			end := x + 1
			for end < len(looks) && looks[end].bg == looks[x].bg {
				end++
			}
			if looks[x].bg != ground {
				fmt.Fprintf(&b, `<rect class="%s" x="%d" y="%d" width="%d" height="%d"/>`+"\n", looks[x].bg, margin+x*cellW, top, (end-x)*cellW, cellH)
			}
			x = end
		}
		row := dark[y]
		for x := 0; x < len(row); {
			t, left := row[x].text, margin+x*cellW
			path, isLine := lines[t]
			switch {
			case strings.TrimSpace(t) == "" || strings.HasPrefix(t, holder):
				x++
			case isLine:
				end := x + 1
				for (t == "─" || t == "━") && end < len(row) && row[end].text == t && looks[end].fg == looks[x].fg {
					end++
				}
				if end > x+1 {
					path = fmt.Sprintf("M0 9.5h%d", (end-x)*cellW)
				}
				heavy := ""
				if t == "━" || t == "┃" {
					heavy = " h"
				}
				fmt.Fprintf(&b, `<path class="%s%s" transform="translate(%d %d)" d="%s"/>`+"\n", looks[x].fg, heavy, left, top, path)
				x = end
			case !plain(t): // in the middle of its cell, whatever font has it
				wide := max(row[x].wide, 1)
				fmt.Fprintf(&b, `<text class="%s%s m" x="%g" y="%d">%s</text>`+"\n", looks[x].fg, looks[x].more, float64(left)+float64(wide*cellW)/2, top+14, escape(t))
				x += wide
			default:
				end, run := x, ""
				for end < len(row) && plain(row[end].text) && looks[end].fg == looks[x].fg && looks[end].more == looks[x].more {
					if row[end].text == " " && end+1 < len(row) && row[end+1].text == " " {
						break
					}
					run += row[end].text
					end++
				}
				run = strings.TrimRight(run, " ")
				n := len([]rune(run))
				fmt.Fprintf(&b, `<text class="%s%s" x="%d" y="%d" textLength="%d">%s</text>`+"\n", looks[x].fg, looks[x].more, left, top+14, n*cellW, escape(run))
				x += n
			}
		}
		out = append(out, b.String())
	}
	if hold.Empty() {
		return append(out, ""), nil
	}
	if f.cover == "" {
		return nil, fmt.Errorf("there is a cover that wasn't expected")
	}
	src, err := png.Decode(bytes.NewReader(demo.Cover(f.cover)))
	if err != nil {
		return nil, err
	}
	return append(out, fmt.Sprintf(`<image x="%d" y="%d" width="%d" height="%d" href="data:image/png;base64,%s"/>`+"\n",
		margin+hold.Min.X*cellW, margin+hold.Min.Y*cellH, hold.Dx()*cellW, hold.Dy()*cellH, small(src))), nil
}

// hexColour returns a colour for the web; some are greys by number.
func hexColour(c string) string {
	if n, err := strconv.Atoi(c); err == nil && n >= 232 && n < 256 {
		return "#" + strings.Repeat(fmt.Sprintf("%02x", 8+10*(n-232)), 3)
	}
	return c
}

// plain says whether any font for a terminal has t in its usual width.
func plain(t string) bool {
	r := []rune(t)
	return len(r) == 1 && (r[0] < 0x250 || strings.ContainsRune("…–—‘’“”", r[0]))
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// small returns a cover in few bytes: it has few colours.
func small(src image.Image) string {
	var colours color.Palette
	seen := map[color.Color]bool{}
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			if c := src.At(x, y); !seen[c] {
				seen[c] = true
				colours = append(colours, c)
			}
		}
	}
	to := src
	if len(colours) <= 256 {
		p := image.NewPaletted(src.Bounds(), colours)
		draw.Draw(p, p.Bounds(), src, src.Bounds().Min, draw.Src)
		to = p
	}
	var b bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, to)
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestDrawSVG(t *testing.T) {
	one := grid("\x1b[38;2;255;0;0mred\x1b[0m  ● ──\n\x1b[7mon\x1b[0m 127.0.0.1:12345 & more")
	got, err := drawSVG(frame{dark: one, light: one})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`textLength="27">red</text>`, `class="c3 m"`, `d="M0 9.5h18"`, "on</text>", "nas.home:8443", "&amp; more"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %s in\n%s", want, got)
		}
	}
	if strings.Contains(string(got), "127.0") {
		t.Error("an address of this computer")
	}
	if _, err := drawSVG(frame{dark: one, light: grid("other\nscreen")}); err == nil {
		t.Error("two different screens in one picture")
	}

	two, err := drawSVG(frame{dark: one, light: one, hold: time.Second}, frame{dark: grid("green\nnot"), light: grid("green\nnot"), hold: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"4.00s step-end", "25.000%{visibility:hidden}", "25.000%{visibility:visible}", `class="z"`, "reduced-motion"} {
		if !strings.Contains(string(two), want) {
			t.Errorf("no %s in\n%s", want, two)
		}
	}
}
