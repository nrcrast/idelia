package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/suggest"
)

func TestMonday(t *testing.T) {
	for day, want := range map[string]string{"2026-12-21": "2026-12-21", "2026-12-27": "2026-12-21", "2027-01-01": "2026-12-28"} {
		d, _ := time.Parse(time.DateOnly, day)
		if got := monday(d.Add(23 * time.Hour)).Format(time.DateOnly); got != want {
			t.Errorf("%s: %s", day, got)
		}
	}
}

func TestDamagedWeeksArentOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weeks.json")
	if ws, err := loadWeeks(path); ws != nil || err != nil {
		t.Errorf("no file: %v %v", ws, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadWeeks(path); err == nil {
		t.Error("no error")
	}
}

func TestArtistsRestAndSongsStayAway(t *testing.T) {
	list := func(monday, artist string) week {
		return week{Monday: monday, Tracks: []suggest.Track{{Track: listenbrainz.Track{Title: "Song"}, Artist: artist}}}
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
	this, before, artists, songs := split([]week{list("2025-06-02", "Long Ago"), list("2026-11-23", "Lately"), list("2026-12-21", "Now")}, now)
	if this == nil || len(before) != 2 || artists["long ago"] || !artists["lately"] || artists["now"] {
		t.Errorf("%v %d %v", this, len(before), artists)
	}
	for artist, want := range map[string]bool{"Long Ago": true, "Lately": true, "Now": false} {
		if songs[suggest.SongKey(artist, "Song")] != want {
			t.Errorf("%s: %v", artist, !want)
		}
	}
}
