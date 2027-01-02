package app_test

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/app"
)

// The horn is on the first screen where there is room, and never takes any from
// the form.
func TestLogoOnFirstScreen(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		w, h int
		horn bool
	}{{60, 16, false}, {80, 20, false}, {80, 24, true}, {140, 50, true}} {
		s := start(t, x.w, x.h, app.Options{ConfigPath: filepath.Join(t.TempDir(), "config.yaml"), CacheDir: t.TempDir()})
		s.sees("♫ idelia", "Kind", "Address", "Password", "[ Add ]", "[ Quit ]")
		if has := strings.Contains(s.now(), "▄█████████"); has != x.horn {
			t.Errorf("%d by %d: the horn is there: %v\n%s", x.w, x.h, has, s.now())
		}
		s.quit()
	}
}

// The web player has its icon in the page, as its policy lets it load none.
func TestPageHasLogo(t *testing.T) {
	t.Parallel()
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	m := regexp.MustCompile(`rel="icon" type="image/svg\+xml" href="data:image/svg\+xml;base64,([^"]+)"`).FindStringSubmatch(read("web/index.html"))
	if m == nil {
		t.Fatal("the page has no icon")
	}
	if b, err := base64.StdEncoding.DecodeString(m[1]); err != nil || string(b) != read("docs/assets/icon.svg") {
		t.Errorf("it isn't docs/assets/icon.svg: %v", err)
	}
}
