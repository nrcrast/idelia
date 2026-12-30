//go:build js

package main

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"syscall/js"
)

// picture is a cover with the file that it came from, which the browser can
// show as it is.
type picture struct {
	image.Image
	file []byte
}

// pictures lays covers over the page's terminal. The text below has only
// spaces, in a colour that is the picture's number, so the page finds where it
// belongs and what is in front of it. They are non-breaking ones, as Bubble Tea
// drops the colour of others.
type pictures struct{ term js.Value }

// Send returns once the browser can draw the picture.
func (p pictures) Send(img image.Image, id uint32) (string, error) {
	pic, ok := img.(picture)
	if !ok {
		return "", errors.New("not from a server")
	}
	_, err := await(p.term.Call("picture", id, toJS(pic.file)))
	return "", err
}

func (p pictures) Size(id uint32, w, h int) string {
	p.term.Call("pictureSize", id, w, h)
	return ""
}

func (p pictures) Forget(id uint32) string {
	p.term.Call("forget", id)
	return ""
}

func (p pictures) Text(id uint32, w, h int) string {
	line := fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", id>>16&255, id>>8&255, id&255, strings.Repeat("\u00a0", max(w, 0)))
	return strings.TrimSuffix(strings.Repeat(line+"\n", max(h, 0)), "\n")
}
