package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// shelf gives the albums of artists genres and years.
func shelf(year int, genres []string, names ...string) []subsonictest.Album {
	as := artists(names...)
	for i := range as {
		as[i].Year, as[i].Genres = year+i%3, genres
	}
	return as
}

func TestStations(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var all []subsonictest.Album
	all = append(all, shelf(1979, []string{"Post-Punk"}, "Old 1", "Old 2", "Old 3", "Old 4", "Old 5", "Old 6", "Old 7")...)
	all = append(all, shelf(2004, []string{"Rock", "Post-Punk Revival"}, "Late")...)
	all = append(all, shelf(1980, []string{"Folk"}, "Folky")...)
	all = append(all, shelf(1980, []string{"New Wave", "Christmas"}, "Santa")...)
	srv := subsonictest.New(t, time.Minute, all...)
	o := withServer(t, srv)
	if o.QueuePath == "" {
		o.QueuePath = filepath.Join(t.TempDir(), "queue.json")
	}
	s := startHome(t, 130, 34, o)
	s.sees("+ New station")
	s.press("N")
	s.sees("which genre?", "Any genre", "27 albums by 9 artists", "Post-punk & new wave", "24 albums by 8 artists", "Christmas")
	s.press("down", "enter")
	s.sees("Post-punk & new wave from when?", "Any time", "1970s", "7 albums by 7 artists", "1980s", "14 albums by 7 artists", "2000s")
	s.press("esc")
	s.sees("which genre?")
	s.press("enter")
	s.sees("Post-punk & new wave from when?")
	s.press("G", "enter")
	s.sees("Years:", "Such as 1978-1986")
	for _, k := range "1900-1910" {
		s.press(string(k))
	}
	s.sees("There is nothing from 1900–1910")
	s.press("enter") // does nothing
	for range 9 {
		s.press("backspace")
	}
	for _, k := range "1978-1986" {
		s.press(string(k))
	}
	s.sees("21 albums by 7 artists")
	s.press("enter")
	s.sees("Playing · station Post-punk & new wave, 1978–1986", "Stations")
	s.press("6")
	s.sees("50 tracks", "more will follow")
	s.press("G", "enter")
	s.sees("100 tracks")

	// It stays on Home and goes on after a new start.
	s.quit()
	b, err := os.ReadFile(o.QueuePath)
	if err != nil {
		t.Fatal(err)
	}
	var kept player.Saved
	if err := json.Unmarshal(b, &kept); err != nil {
		t.Fatal(err)
	}
	last := map[string]int{}
	for i, x := range kept.Queue {
		if !strings.HasPrefix(x.Artist, "Old") {
			t.Errorf("%s isn't of the station", x.Artist)
		}
		if at, ok := last[x.Artist]; ok && i-at <= 5 {
			t.Errorf("%s returns after %d tracks", x.Artist, i-at)
		}
		last[x.Artist] = i
	}
	s = startHome(t, 130, 34, o)
	s.sees("Post-punk & new wave, 1978–1986", "21 albums by 7 artists")
	s.press("6", "G", "enter")
	s.sees("150 tracks", "station Post-punk & new wave")

	// A radio can be kept, too.
	s.press("3")
	s.sees("10 artists")
	s.press("R")
	s.sees("radio like Folky")
	s.press("1", ".")
	s.sees("keep on Home: Like Folky")
	s.press("G", "up", "up", "up", "up", "up", "up", "enter")
	s.sees("Like Folky", "music like this artist")

	// Removing asks first.
	s.press("g", "down", "down", "down", "down", "down", "down", "x") // after six to rediscover
	s.sees("Press x again to remove the station Like Folky")
	s.press("x")
	s.sees("The station Like Folky is removed")
	s.quit()
	b, err = os.ReadFile(filepath.Join(filepath.Dir(o.QueuePath), "stations.json"))
	if err != nil || string(b) != `[{"genre":"Post-punk \u0026 new wave","from":1978,"to":1986}]` {
		t.Errorf("kept %s, %v", b, err)
	}
}
