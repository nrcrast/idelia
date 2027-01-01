package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Every part that idelia opens is in the documentation, with that name.
func TestDocsExist(t *testing.T) {
	for _, p := range append(docsTabs[:], docsStart, docsBrowser, docsServer, docsSettings, docsLyrics) {
		b, err := os.ReadFile("../../docs/" + p.page + ".md")
		if err != nil {
			t.Error(err)
			continue
		}
		mark := "# "
		if p.heading != "" {
			mark = "## "
			if is := strings.ReplaceAll(regexp.MustCompile(`[^a-z0-9 -]`).ReplaceAllString(strings.ToLower(p.name), ""), " ", "-"); is != p.heading {
				t.Errorf("%q is at #%s, not at #%s", p.name, is, p.heading)
			}
		}
		if !strings.Contains(string(b), "\n"+mark+p.name+"\n") {
			t.Errorf("docs/%s.md has no heading %q", p.page, p.name)
		}
	}
}
