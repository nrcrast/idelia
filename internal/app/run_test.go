package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/suggest"
)

func TestRunWith(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		command []string
		want    string // in the error
	}{
		{[]string{"cat"}, ""},
		{[]string{"true"}, ""}, // doesn't read its input
		{[]string{"false"}, "exit status 1"},
		{[]string{"no-such-program"}, "there is no program no-such-program"},
		{[]string{"/no/such/program"}, "there is no program /no/such/program"},
		{[]string{"sh", "-c", `printf 'a\nbad \033[2Jnews\n\n' >&2; exit 1`}, "bad "},
		{[]string{"sh", "-c", "sleep 60 & sleep 60"}, "sh took too long"},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		from := time.Now()
		_, err := runWith(ctx, handLimit, c.command, []byte(strings.Repeat("x", 1<<20)))
		cancel()
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "\x1b")) {
			t.Errorf("%q: %v", c.command, err)
		}
		if d := time.Since(from); d > 5*time.Second {
			t.Errorf("%q took %v", c.command, d)
		}
	}
}

func TestHandOverOnce(t *testing.T) {
	dir := t.TempDir()
	give := handOver(filepath.Join(dir, "handed.json"))
	command := []string{"sh", "-c", "cat >/dev/null; echo >> " + filepath.Join(dir, "runs")}
	m := suggest.NewMessage(suggest.Monday(time.Now()), nil, suggest.Reactions{}, suggest.NewOwned(nil), nil)
	size := func() int {
		b, _ := os.ReadFile(filepath.Join(dir, "runs"))
		return len(b)
	}
	for range 2 {
		if err := give(context.Background(), command, m); err != nil || size() != 1 {
			t.Fatal(err)
		}
	}
	if err := give(context.Background(), []string{"false"}, m); err == nil { // another command hasn't had it
		t.Error("not run")
	}
}
