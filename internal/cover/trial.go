package cover

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"strings"

	"github.com/charmbracelet/colorprofile"
)

// Trial draws an invented cover in every way, to see what a terminal can do.
func Trial(w io.Writer, getenv func(string) string, colours colorprofile.Profile) error {
	const wide, high, id = 28, 14, 0x51d311
	img := card()
	names := map[Way]string{Pictures: "real pictures", Coarse: "coarse", Off: "off"}
	program := strings.TrimSpace(getenv("TERM_PROGRAM") + " " + getenv("TERM_PROGRAM_VERSION"))
	if program == "" {
		program = "doesn't say its name"
	}
	sent, err := Send(img, id)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Terminal: %q, TERM=%q, %s.\nidelia would choose here: %s\n\n1. Coarse (setting \"coarse\"):\n%s\n\n2. Real pictures (setting \"pictures\"); odd characters or nothing means no:\n%s%s%s\n\n3. The way of iTerm2, which idelia can't use yet; nothing means no:\n\x1b]1337;File=inline=1;width=%d;height=%d;size=%d:%s\a\n\n",
		program, getenv("TERM"), map[colorprofile.Profile]string{colorprofile.TrueColor: "all colours", colorprofile.ANSI256: "256 colours", colorprofile.ANSI: "16 colours", colorprofile.Ascii: "no colours", colorprofile.NoTTY: "no colours"}[colours],
		names[Best(getenv, colours)], Blocks(img, wide, high), sent, Size(id, wide, high), Text(id, wide, high),
		wide, high, b.Len(), base64.StdEncoding.EncodeToString(b.Bytes()))
	return err
}

// card is a sun over hills.
func card() image.Image {
	const n = 480
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			f, fx, fy := float64(y)/n, float64(x), float64(y)
			c := color.RGBA{uint8(40 + 200*f), uint8(30 + 90*f), uint8(90 + 40*f), 255}
			switch {
			case min(x, y, n-1-x, n-1-y) < 30:
				c = color.RGBA{236, 226, 204, 255}
			case fy > 382+30*math.Sin(fx/45+2):
				c = color.RGBA{14, 26, 40, 255}
			case fy > 322+38*math.Sin(fx/68):
				c = color.RGBA{34, 60, 80, 255}
			case math.Hypot(fx-300, fy-195) < 82:
				c = color.RGBA{255, 214, 120, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
