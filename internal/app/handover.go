package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

const handLimit = 30 * time.Second

// handed is the last message that a command took.
type handed struct {
	Command []string
	Message suggest.Message
}

// handOver returns a function that gives a message to a command, unless it had
// the same before. path is where the last one is kept.
func handOver(path string) func(context.Context, []string, suggest.Message) error {
	return func(ctx context.Context, command []string, m suggest.Message) error {
		now, err := json.Marshal(handed{command, m})
		if err != nil {
			return err
		}
		if was, err := os.ReadFile(path); err == nil && bytes.Equal(was, now) {
			return nil
		}
		in, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if err := runWith(ctx, command, append(in, '\n')); err != nil {
			return err
		}
		return writeFile(path, now)
	}
}

// runWith runs a command with an input. Its output is dropped.
func runWith(ctx context.Context, command []string, in []byte) error {
	ctx, cancel := context.WithTimeout(ctx, handLimit)
	defer cancel()
	c := exec.CommandContext(ctx, command[0], command[1:]...)
	errs := &tail{}
	c.Stdin, c.Stderr = bytes.NewReader(in), errs
	// In a session of its own it can't ask for a password in the middle of the
	// screen, as ssh would.
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) } // with all it has started
	c.WaitDelay = 2 * time.Second
	err := c.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%s took too long", command[0])
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("there is no program %s", command[0])
	case errors.As(err, &exit) && errs.last() != "":
		return errors.New(errs.last())
	}
	return fmt.Errorf("%s: %w", command[0], err)
}

// tail keeps the end of what is written.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if n := len(t.b) - 2000; n > 0 {
		t.b = t.b[n:]
	}
	return len(p), nil
}

// last returns the last line that says something.
func (t *tail) last() string {
	ls := strings.Split(strings.TrimSpace(string(t.b)), "\n")
	return music.Printable(strings.TrimSpace(ls[len(ls)-1]))
}
