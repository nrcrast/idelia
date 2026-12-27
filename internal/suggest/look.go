package suggest

import (
	"context"
	"sync"

	"github.com/nrcrast/idelia/internal/music"
)

const lookers = 4 // tracks looked for at the same time

// Look finds out which tracks are in libraries, by the ID of the suggestion.
// The first must libraries have to answer.
func Look(ctx context.Context, week []Track, libs []music.Library, must int) (map[string]music.Track, error) {
	found := map[string]music.Track{}
	var failed error
	var mu sync.Mutex
	var wg sync.WaitGroup
	turn := make(chan struct{}, lookers)
	for _, t := range week {
		wg.Go(func() {
			turn <- struct{}{}
			defer func() { <-turn }()
			at, ok, err := find(ctx, t, libs, must)
			mu.Lock()
			defer mu.Unlock()
			if ok {
				found[t.ID] = at
			}
			if err != nil {
				failed = err
			}
		})
	}
	wg.Wait()
	return found, failed
}

func find(ctx context.Context, t Track, libs []music.Library, must int) (music.Track, bool, error) {
	for i, l := range libs {
		// Servers differ in how they read a name, so the title alone is tried,
		// too.
		for _, text := range []string{t.Title + " " + t.Artist, t.Title} {
			ts, err := l.Search(ctx, text)
			if err != nil {
				if i < must {
					return music.Track{}, false, err
				}
				break
			}
			for _, x := range ts {
				if t.Is(x) {
					return x, true, nil
				}
			}
		}
	}
	return music.Track{}, false, nil
}

// Tried returns the tracks of albums that were there to try, in l, and are
// owned by now.
func Tried(ctx context.Context, l music.Library, as []music.Album, own Owned) ([]Song, error) {
	var out []Song
	for _, al := range as {
		if !own.Album(al.Artist, al.Title) {
			continue
		}
		ts, err := l.Tracks(ctx, al.ID)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			out = append(out, Song{Artist: t.Artist, Title: t.Title, Album: t.Album})
		}
	}
	return out, nil
}
