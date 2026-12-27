package suggest

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/music"
)

func TestNewMessage(t *testing.T) {
	song := func(id, artist, album string) Track {
		return Track{Track: listenbrainz.Track{ID: id, Title: "T" + id, Album: album}, Artist: artist}
	}
	m := NewMessage(time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		[]Track{song("1", "New", "A"), song("2", "Hidden", "A"), song("3", "Known", "A"), song("4", "Mine", "Got It"), song("5", "Mixed", "A")},
		Reactions{No: []string{"hidden"}, Known: []string{"known"}, Wishes: []Wish{{Artist: "Mine", Album: "Got it!"}, {Artist: "X", Album: "Y", Title: "One"}, {Artist: "X", Album: "Y", Title: "Two"}, {Artist: "Z", Date: "2027-01-22"}}},
		NewOwned([]music.Album{{Artist: "Mine", Title: "Got It"}}), map[string]bool{"5": true, "1": false})
	b, err := json.Marshal(m)
	const want = `{"version":1,"week":"2026-12-21","tracks":[{"artist":"New","title":"T1","album":"A","recording":"1"}],` +
		`"wishes":[{"artist":"X","album":"Y"},{"artist":"Z","date":"2027-01-22"}],"hidden":["hidden"],"owned":[]}`
	if err != nil || string(b) != want {
		t.Errorf("%s\n%v", b, err)
	}
}

func TestIs(t *testing.T) {
	x := Track{Track: listenbrainz.Track{Title: "Don’t Go"}, Artist: "The Go‐Betweens"}
	for _, c := range []struct {
		artist, title string
		want          bool
	}{{"The Go-Betweens", "Don't go", true}, {"The Go-Betweens feat. Somebody", "Dont Go", true}, {"The Go-Betweens", "Don't Go (Live)", false}, {"Go", "Don't Go", false}} {
		if x.Is(music.Track{Artist: c.artist, Title: c.title}) != c.want {
			t.Error(c)
		}
	}
}
