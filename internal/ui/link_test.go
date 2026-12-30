package ui

import (
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/suggest"
)

// A wish may come from another device, with any link.
func TestLinksAreQobuz(t *testing.T) {
	a := &App{}
	const good = "https://www.qobuz.com/us-en/interpreter/x/1"
	if l := a.link(suggest.Wish{Artist: "X", Qobuz: good}); l != good {
		t.Error(l)
	}
	for _, bad := range []string{"smb://evil/share", "file:///bin/sh", "/bin/sh", "-e", "http://www.qobuz.com/x", "https://www.qobuz.com.evil/x", "https://evil/www.qobuz.com", "https://www.qobuz.com@evil/", "https://me@www.qobuz.com/", "%"} {
		if l := a.link(suggest.Wish{Artist: "X", Qobuz: bad}); !strings.HasPrefix(l, "https://www.qobuz.com/us-en/search/") {
			t.Errorf("%s: %s", bad, l)
		}
	}
}
