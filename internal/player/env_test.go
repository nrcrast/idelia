package player

import (
	"os"
	"slices"
	"testing"
)

func TestSoundEnv(t *testing.T) {
	dir := t.TempDir()
	set := "XDG_RUNTIME_DIR=" + dir
	for name, c := range map[string]struct {
		env  []string
		dir  string
		want []string
	}{
		"missing":       {[]string{"A=1"}, dir, []string{"A=1", set}},
		"empty":         {[]string{"XDG_RUNTIME_DIR="}, dir, []string{"XDG_RUNTIME_DIR=", set}},
		"already set":   {[]string{"XDG_RUNTIME_DIR=/x"}, dir, []string{"XDG_RUNTIME_DIR=/x"}},
		"no such place": {[]string{"A=1"}, dir + "/none", []string{"A=1"}},
	} {
		if got := soundEnv(c.env, c.dir); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if os.Getuid() != 0 {
		if got := soundEnv(nil, "/"); len(got) != 0 {
			t.Errorf("someone else's folder: %q", got)
		}
	}
}
