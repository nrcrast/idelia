package app_test

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// counted is a terminal that only counts what it gets.
type counted struct{ n atomic.Int64 }

func (c *counted) Write(b []byte) (int, error) { c.n.Add(int64(len(b))); return len(b), nil }

// TestSpeed says how much work the screen is with a large library:
//
//	IDELIA_SPEED=1 go test -v -run TestSpeed ./internal/app
func TestSpeed(t *testing.T) {
	if os.Getenv("IDELIA_SPEED") == "" {
		t.Skip("only on request")
	}
	var as []subsonictest.Album
	for i := range 10_000 {
		as = append(as, subsonictest.Album{ID: fmt.Sprint("x", i), Title: fmt.Sprintf("Album %05d", i), Artist: fmt.Sprintf("Artist %04d", i/5), Year: 1950 + i%70, Tracks: []string{"One"}})
	}
	o := withServer(t, subsonictest.New(t, time.Minute, as...))
	o.Static, o.MPVArgs, o.Covers = true, []string{"--ao=null"}, "coarse"
	a, end, err := app.New(o)
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	s := &screen{t: t, w: 200, h: 50}
	var out counted
	s.prog = tea.NewProgram(model{a, s}, tea.WithInput(nil), tea.WithOutput(&out), tea.WithAltScreen(), tea.WithoutSignalHandler())
	done := make(chan struct{})
	go func() { _, _ = s.prog.Run(); close(done) }()
	s.size(200, 50)
	s.press("2")
	for limit := time.Now().Add(60 * time.Second); !strings.Contains(s.now(), "10,000 albums") && !strings.Contains(s.now(), "10000 albums"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("the library isn't there:\n%s", s.now())
		}
	}
	time.Sleep(time.Second)

	const keys = 1000
	busy := func() time.Duration {
		var u syscall.Rusage
		_ = syscall.Getrusage(syscall.RUSAGE_SELF, &u)
		return time.Duration(u.Utime.Nano() + u.Stime.Nano())
	}
	for range 3 {
		work, wrote, at := busy(), out.n.Load(), time.Now()
		for range keys { // as fast as it takes them
			s.press("down")
		}
		s.press("home")
		s.until("not at the top", func(f string) bool { return strings.Contains(f, "Album 00000") })
		t.Logf("%d keys: %v for each, %v of work for each, %d bytes for each", keys, (time.Since(at) / keys).Round(time.Microsecond), ((busy() - work) / keys).Round(time.Microsecond), (out.n.Load()-wrote)/keys)
	}
	work, wrote := busy(), out.n.Load()
	for range 200 { // held down
		s.press("down")
		time.Sleep(15 * time.Millisecond)
	}
	t.Logf("a key held down for 3 s: %v of work, %d bytes", (busy() - work).Round(time.Millisecond), out.n.Load()-wrote)
	s.prog.Quit()
	<-done
}
