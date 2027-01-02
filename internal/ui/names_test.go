package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each feature has one name; docs/contributing.md has them all. These are names
// to avoid in what people read.
var oldNames = regexp.MustCompile(`(?i)\b(recommendations?|recommended|new music|songs?|new screen|tracks? of the week|weekly (track )?lists?|wanted music|favou?rites|fetchers?|add-ons?)\b`)

func TestNames(t *testing.T) {
	look := func(at, text string) {
		if m := oldNames.FindString(text); m != "" {
			t.Errorf("%s: %q isn't a name to use; see Names in docs/contributing.md", at, m)
		}
	}
	// What the program says.
	for _, dir := range []string{"../ui", "../app", "../page", "../../cmd"} {
		err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			set := token.NewFileSet()
			f, err := parser.ParseFile(set, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
					look(set.Position(l.Pos()).String(), l.Value)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Error(err)
		}
	}
	pages, err := filepath.Glob("../../docs/*.md")
	if err != nil || len(pages) == 0 {
		t.Fatal("no documentation: ", err)
	}
	for _, path := range append(pages, "../../README.md") {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
			continue
		}
		text := string(b)
		switch filepath.Base(path) {
		case "contributing.md": // the table has the names to avoid
			before, after, _ := strings.Cut(text, "\n## Names\n")
			_, after, _ = strings.Cut(after, "\n## ")
			text = before + after
		case "how-suggestions-work.md": // studies have names of their own
			text, _, _ = strings.Cut(text, "\n## Research\n")
		}
		look(path, text)
	}
}

// Copies of idelia in use open parts of the page "usage", which lead on.
func TestOldDocsLeadOn(t *testing.T) {
	b, err := os.ReadFile("../../docs/usage.html")
	if err != nil {
		t.Fatal(err)
	}
	moved := regexp.MustCompile(`"([a-z-]+)": "([a-z-]+)(?:#([a-z-]+))?"`).FindAllStringSubmatch(string(b), -1)
	if len(moved) < 20 {
		t.Fatalf("only %d parts", len(moved))
	}
	for _, m := range moved {
		page, err := os.ReadFile("../../docs/" + m[2] + ".md")
		if err != nil {
			t.Error(err)
			continue
		}
		found := m[3] == ""
		for _, h := range regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(string(page), -1) {
			found = found || strings.ReplaceAll(strings.ToLower(h[1]), " ", "-") == m[3]
		}
		if !found {
			t.Errorf("%s leads to %s#%s, which doesn't exist", m[1], m[2], m[3])
		}
	}
}
