//go:build js

package tea

import (
	"errors"
	"os"
)

// A page has no terminal of its own: the program is given its input, output
// and size.

const suspendSupported = false

func (p *Program) initInput() error { return nil }

func openInputTTY() (*os.File, error) { return nil, errors.New("a page has no terminal") }

func (p *Program) listenForResize(done chan struct{}) { close(done) }

func suspendProcess() {}
