package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

func TestDiscTitles(t *testing.T) {
	t.Parallel()
	needMPV(t)
	srv := subsonictest.New(t, time.Minute,
		subsonictest.Album{ID: "a", Title: "Box", Artist: "Aaa", Tracks: []string{"One", "Two", "Three", "Four", "Five"}, PerDisc: 2, DiscTitles: []string{"", "The \x1b[2JOutside"}},
		subsonictest.Album{ID: "b", Title: "Single", Artist: "Bbb", Tracks: []string{"Alone"}, DiscTitles: []string{"Not needed"}})
	s := startHome(t, 130, 30, withServer(t, srv))
	s.press("2")
	s.sees("Disc 1 ", "Disc 2 · The [2JOutside", "Disc 3 ", "Five")
	s.press("right", "down", "down", "enter") // the headings aren't in the way
	s.sees("▸ ", "3 of 5", "Three  Aaa")
	s.press("left", "down")
	s.sees("Alone")
	if f := s.now(); strings.Contains(f, "Disc 1") || strings.Contains(f, "Not needed") {
		t.Errorf("a single disc has a heading:\n%s", f)
	}
}
