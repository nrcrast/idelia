package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every key that does something has to be in the help.
func TestHelpHasAllKeys(t *testing.T) {
	var all strings.Builder
	for _, k := range helpKeys {
		all.WriteString(" " + k[0] + " " + k[1] + " ")
	}
	var src strings.Builder
	for _, f := range []string{"ui.go", "screens.go", "playlists.go", "discover.go", "home.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	n := 0
	for _, m := range regexp.MustCompile(`(?:act|run)\("([^"\s])"|case "([^"0-9hjkl=])"`).FindAllStringSubmatch(src.String(), -1) {
		k := m[1] + m[2]
		if n++; !strings.Contains(all.String(), " "+k+" ") {
			t.Errorf("%s isn't in the help", k)
		}
	}
	if n < 30 {
		t.Errorf("only %d keys found in the code", n)
	}
}
