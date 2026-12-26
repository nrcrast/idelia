package panel

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

func th() theme.Theme { t, _ := theme.Get("nord"); return t }

func TestExactSizeAndTitle(t *testing.T) {
	out := Render(th(), Opts{Title: "Results", Counter: "12 files", Width: 30, Height: 4}, "one\nthree lines here\nwon't fit\ndropped")
	lines := strings.Split(ansi.Strip(out), "\n")
	want := []string{
		"╭─ Results · 12 files ───────╮",
		"│one                         │",
		"│three lines here            │",
		"╰────────────────────────────╯",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(lines, "\n"))
	}
	for _, l := range lines {
		if ansi.StringWidth(l) != 30 {
			t.Fatalf("width %d: %q", ansi.StringWidth(l), l)
		}
	}
}

func TestTruncation(t *testing.T) {
	out := ansi.Strip(Render(th(), Opts{Title: "A very long title indeed", Width: 16, Height: 3}, strings.Repeat("x", 40)))
	lines := strings.Split(out, "\n")
	if lines[0] != "╭─ A very lo… ─╮" || lines[1] != "│"+strings.Repeat("x", 14)+"│" {
		t.Fatalf("got\n%s", out)
	}
	if Render(th(), Opts{Width: 1, Height: 1}, "") != "" {
		t.Fatal("tiny panel")
	}
	if l := strings.Split(ansi.Strip(Render(th(), Opts{Title: "Hi", Width: 5, Height: 2}, "")), "\n")[0]; l != "╭───╮" {
		t.Fatalf("no room for title: %q", l)
	}
}

func TestFocusColour(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	f := Render(th(), Opts{Title: "Files", Focused: true, Width: 12, Height: 3}, "")
	u := Render(th(), Opts{Title: "Files", Width: 12, Height: 3}, "")
	if f == u || ansi.Strip(f) != ansi.Strip(u) {
		t.Fatal("focus should change colour only")
	}
	if !strings.Contains(f, "136;192;208") { // nord FocusBorder #88C0D0
		t.Fatalf("focus colour missing: %q", f)
	}
}

func TestInnerOrigin(t *testing.T) {
	if w, h := Inner(10, 5); w != 8 || h != 3 {
		t.Fatal(w, h)
	}
	if x, y := Origin(); x != 1 || y != 1 {
		t.Fatal(x, y)
	}
}

func TestCounterDroppedBeforeTitle(t *testing.T) {
	l := strings.Split(ansi.Strip(Render(th(), Opts{Title: "History", Counter: "2 running", Width: 16, Height: 2}, "")), "\n")[0]
	if l != "╭─ History ────╮" {
		t.Fatalf("got %q", l)
	}
}

func TestCounterShortened(t *testing.T) {
	l := strings.Split(ansi.Strip(Render(th(), Opts{Title: "Downloads", Counter: "18 files, 9 unfinished", Width: 30, Height: 2}, "")), "\n")[0]
	if l != "╭─ Downloads · 18 files, 9… ─╮" {
		t.Fatalf("got %q", l)
	}
}
