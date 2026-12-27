package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

// rest is how many weeks an artist stays away after a week's list.
const rest = 4

// week is the list of tracks of one week.
type week struct {
	Monday string // 2026-12-21
	For    string // whom, and with which settings
	Tracks []suggest.Track
}

func monday(t time.Time) time.Time { return suggest.Monday(t) }

// loadWeeks returns all lists so far: no song is suggested twice.
func loadWeeks(path string) ([]week, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var all []week
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil {
		return nil, fmt.Errorf("the lists of earlier weeks can't be read: %w", err)
	}
	return all, nil
}

// split returns this week's list, if there is one, the others, the artists
// that rest, and all songs of the others.
func split(ws []week, now time.Time) (this *week, before []week, artists, songs map[string]bool) {
	artists, songs = map[string]bool{}, map[string]bool{}
	first := monday(now).AddDate(0, 0, -7*rest).Format(time.DateOnly)
	for _, w := range ws {
		if this == nil && w.Monday == monday(now).Format(time.DateOnly) {
			this = &w
			continue
		}
		before = append(before, w)
		for _, t := range w.Tracks {
			songs[suggest.SongKey(t.Artist, t.Title)] = true
			if w.Monday >= first {
				artists[music.Fold(t.Artist)] = true
			}
		}
	}
	return this, before, artists, songs
}
