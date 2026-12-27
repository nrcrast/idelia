package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func TestPlaysAreKeptUntilCounted(t *testing.T) {
	srv := subsonictest.New(t, time.Second, subsonictest.Album{ID: "a", Title: "A", Artist: "X", Tracks: []string{"One", "Two"}})
	c, err := subsonic.New("Home", srv.URL, subsonic.NewCredentials(subsonictest.User, subsonictest.Password))
	if err != nil {
		t.Fatal(err)
	}
	from := &sources{libs: map[string]music.Library{"Home": c}}
	path := filepath.Join(t.TempDir(), "plays.json")
	one, two := music.Track{ID: "a-1", Library: "Home"}, music.Track{ID: "elsewhere", Title: "Two", Number: 2, Library: "Disk", Twins: []music.Copy{{Library: "Home", ID: "a"}}}
	at := time.UnixMilli(1700000000000)

	srv.SetDown(true)
	p := newPlays(path, from)
	for _, x := range []music.Track{one, two, {ID: "only here", Library: "Disk"}} {
		if err := p.report(x, true, at); err != nil {
			t.Errorf("%s: %v", x.ID, err)
		}
	}
	if len(p.pending) != 2 {
		t.Fatalf("%d kept", len(p.pending))
	}

	// Another start sends them, with their time.
	srv.SetDown(false)
	p = newPlays(path, from)
	if err := p.send(t.Context()); err != nil {
		t.Fatal(err)
	}
	if srv.Count("a-1") != 1 || srv.Count("a-2") != 1 {
		t.Errorf("counted %d and %d times", srv.Count("a-1"), srv.Count("a-2"))
	}
	if last, _ := c.LastPlayed(t.Context(), "a-1"); !last.Equal(at) {
		t.Errorf("played at %s", last)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the file stays: %v", err)
	}

	// A play that was counted, but whose answer got lost, counts once.
	srv.SetMute(true)
	if err := p.report(one, true, at.Add(time.Hour)); err != nil || len(p.pending) != 1 {
		t.Fatalf("%v, %d kept", err, len(p.pending))
	}
	srv.SetMute(false)
	if err := newPlays(path, from).send(t.Context()); err != nil || srv.Count("a-1") != 2 {
		t.Errorf("%v, counted %d times, want 2", err, srv.Count("a-1"))
	}
}
