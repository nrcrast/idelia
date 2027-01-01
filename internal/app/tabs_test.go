package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func TestGuitarTabs(t *testing.T) {
	t.Parallel()
	needMPV(t)
	o := withServer(t, subsonictest.New(t, time.Minute, subsonictest.Album{ID: "a", Title: "Album", Artist: "Ann & Co", Tracks: []string{"One Song (2011 Remaster)"}}))
	links, fails := make(chan string, 4), false
	o.OpenLink = func(l string) error {
		links <- l
		if fails {
			return errors.New("no browser")
		}
		return nil
	}
	s := start(t, 200, 42, o)
	s.sees("One Song")
	s.press("T")
	s.sees("Play a track first")
	s.press("enter")
	s.sees("Playing · 1 of 1")
	s.press("T")
	s.sees("Ultimate Guitar opens in your browser: Ann & Co One Song")
	if l := <-links; l != "https://www.ultimate-guitar.com/search.php?search_type=title&value=Ann+%26+Co+One+Song" {
		t.Error(l)
	}
	s.press("s", "down", "down", "down", "down", "down", "down", "down", "down", "enter")
	s.sees("‹ Songsterr ›")
	saved(t, o.ConfigPath, func(c config.Config) bool { return c.GuitarTabs == "songsterr" })
	fails = true
	s.press("esc", "6", "tab")
	s.sees("T guitar tabs")
	s.press("T")
	s.sees("No browser opened. The page is https://www.songsterr.com/?pattern=Ann")
	<-links
}
