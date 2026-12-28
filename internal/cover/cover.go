// Package cover reads the pictures of albums and draws them with coloured
// characters.
package cover

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// MaxBytes is the largest file that is read.
	MaxBytes  = 20 << 20
	maxPixels = 50_000_000
	side      = 640 // of what is kept in memory, at most
)

// Decode reads a picture and makes it smaller if it is large.
func Decode(b []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("the cover can't be read: %w", err)
	}
	if c.Width < 1 || c.Height < 1 || c.Width > maxPixels/c.Height {
		return nil, errors.New("the cover is too large")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("the cover can't be read: %w", err)
	}
	return scale(img, min(c.Width, side), min(c.Height, side)), nil
}

// scale fits a picture into w by h pixels and keeps its shape.
func scale(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	if b.Dx()*h > b.Dy()*w {
		h = max(b.Dy()*w/b.Dx(), 1)
	} else {
		w = max(b.Dx()*h/b.Dy(), 1)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), img, b, draw.Src, nil)
	return out
}

// Blocks draws a picture in w by h characters. Each has two pixels, one above
// the other. The picture is in the middle, and the rest is empty.
func Blocks(img image.Image, w, h int) string {
	if w < 1 || h < 1 {
		return ""
	}
	p := scale(img, w, 2*h)
	left, top := (w-p.Rect.Dx())/2, (2*h-p.Rect.Dy())/2
	at := func(x, y int) lipgloss.TerminalColor {
		if !(image.Pt(x-left, y-top).In(p.Rect)) {
			return lipgloss.NoColor{}
		}
		c := p.RGBAAt(x-left, y-top)
		return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B))
	}
	lines := make([]string, h)
	for y := range lines {
		var b strings.Builder
		for x := range w {
			up, down := at(x, 2*y), at(x, 2*y+1)
			none := lipgloss.NoColor{}
			switch {
			case up == none && down == none:
				b.WriteByte(' ')
			case up == none:
				b.WriteString(lipgloss.NewStyle().Foreground(down).Render("▄"))
			default:
				b.WriteString(lipgloss.NewStyle().Foreground(up).Background(down).Render("▀"))
			}
		}
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n")
}
