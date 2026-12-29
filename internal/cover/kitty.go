package cover

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
)

// Pictures in the kitty graphics protocol are given to the terminal once, and
// then shown wherever placeholder characters are in the text. The text names
// the picture by its colour. So the picture moves with the text, and the
// library that draws the screen needn't know about it.

// Shower puts real pictures on the screen. What its functions return is
// written to the terminal; Text is part of the screen itself.
type Shower interface {
	Send(img image.Image, id uint32) (string, error)
	Size(id uint32, w, h int) string
	Forget(id uint32) string
	Text(id uint32, w, h int) string
}

// Kitty shows pictures in terminals that have the kitty graphics protocol.
type Kitty struct{}

func (Kitty) Send(img image.Image, id uint32) (string, error) { return Send(img, id) }
func (Kitty) Size(id uint32, w, h int) string                 { return Size(id, w, h) }
func (Kitty) Forget(id uint32) string                         { return Forget(id) }
func (Kitty) Text(id uint32, w, h int) string                 { return Text(id, w, h) }

const placeholder = '\U0010EEEE'

// MaxCells is the most columns or rows that a picture can have.
var MaxCells = len(marks)

// Send returns what gives a picture to the terminal, as number id (below 1<<24).
func Send(img image.Image, id uint32) (string, error) {
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		return "", err
	}
	data := base64.StdEncoding.EncodeToString(b.Bytes())
	var out strings.Builder
	for first := true; first || data != ""; first = false {
		part := data[:min(4096, len(data))]
		data = data[len(part):]
		more := 0
		if data != "" {
			more = 1
		}
		if first {
			fmt.Fprintf(&out, "\x1b_Ga=t,f=100,i=%d,q=2,m=%d;%s\x1b\\", id, more, part)
		} else {
			fmt.Fprintf(&out, "\x1b_Gq=2,m=%d;%s\x1b\\", more, part)
		}
	}
	return out.String(), nil
}

// Size returns what says how many characters a sent picture covers.
func Size(id uint32, w, h int) string {
	return fmt.Sprintf("\x1b_Ga=p,U=1,i=%d,p=1,c=%d,r=%d,q=2\x1b\\", id, w, h)
}

// Forget returns what removes a sent picture from the terminal.
func Forget(id uint32) string { return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id) }

// Text returns the text in which the terminal shows a sent picture.
func Text(id uint32, w, h int) string {
	w, h = min(w, MaxCells), min(h, MaxCells)
	lines := make([]string, max(h, 0))
	for y := range lines {
		var b strings.Builder
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", id>>16&255, id>>8&255, id&255)
		for x := range w {
			b.WriteRune(placeholder)
			b.WriteRune(marks[y])
			b.WriteRune(marks[x])
		}
		b.WriteString("\x1b[39m")
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n")
}
