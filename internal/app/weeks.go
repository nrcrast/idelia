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

func monday(t time.Time) time.Time {
	y, m, d := t.Date()
	back := (int(t.Weekday()) + 6) % 7
	return time.Date(y, m, d-back, 0, 0, 0, 0, time.UTC)
}

// loadWeeks returns the lists that still matter, without a damaged file's.
func loadWeeks(path string, now time.Time) ([]week, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var all, out []week
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil {
		return nil, fmt.Errorf("the lists of earlier weeks can't be read: %w", err)
	}
	first := monday(now).AddDate(0, 0, -7*rest).Format(time.DateOnly)
	for _, w := range all {
		if w.Monday >= first {
			out = append(out, w)
		}
	}
	return out, nil
}

// split returns this week's list, if there is one, and the artists of the
// weeks before.
func split(ws []week, now time.Time) (this *week, before []week, artists map[string]bool) {
	artists = map[string]bool{}
	for _, w := range ws {
		if w.Monday == monday(now).Format(time.DateOnly) {
			this = &w
			continue
		}
		before = append(before, w)
		for _, t := range w.Tracks {
			artists[music.Fold(t.Artist)] = true
		}
	}
	return this, before, artists
}
