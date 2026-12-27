package ui

import (
	"slices"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

// Libraries can be kept apart: they have music to try. It is only shown when
// the user chooses the library, and doesn't count as owned.

// mixed returns the shelves that are shown together, and whose music is owned:
// all but those kept apart. If there are no others, it is those.
func (a *App) mixed() []*shelf {
	if m := slices.DeleteFunc(slices.Clone(a.shelves), func(sh *shelf) bool { return sh.cfg.Apart }); len(m) > 0 {
		return m
	}
	return a.shelves
}

// isApart reports whether a library is kept apart from others.
func (a *App) isApart(library string) bool {
	return !slices.ContainsFunc(a.mixed(), func(sh *shelf) bool { return sh.name() == library })
}

// views returns what can be shown: "" for what is mixed, and each library, if
// that isn't the same.
func (a *App) views() []string {
	out, mixed := []string{""}, a.mixed()
	for _, sh := range a.shelves {
		if len(mixed) > 1 || sh != mixed[0] {
			out = append(out, sh.name())
		}
	}
	return out
}

// sameServer reports whether two libraries are on one server, for one user.
// Its playlists, scans and IDs are the same.
func sameServer(x, y config.Library) bool {
	return x.Type == config.TypeSubsonic && y.Type == x.Type && x.URL == y.URL && x.User == y.User
}

// home returns the shelf that stands for the server of another: it has the
// playlists.
func (a *App) home(sh *shelf) *shelf {
	for _, x := range slices.Concat(a.mixed(), a.shelves) {
		if sameServer(x.cfg, sh.cfg) {
			return x
		}
	}
	return sh
}

// homes returns the names of these libraries' homes, each once.
func (a *App) homes(libraries []string) []string {
	var out []string
	for _, sh := range a.shelves {
		if h := a.home(sh).name(); slices.Contains(libraries, sh.name()) && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// together reports whether two libraries are the same or on one server.
func (a *App) together(x, y string) bool {
	i := slices.IndexFunc(a.shelves, func(sh *shelf) bool { return sh.name() == x })
	j := slices.IndexFunc(a.shelves, func(sh *shelf) bool { return sh.name() == y })
	return x == y || i >= 0 && j >= 0 && sameServer(a.shelves[i].cfg, a.shelves[j].cfg)
}

// noteApart notes the albums kept apart, also under the names of the other
// libraries on their server: a playlist's tracks have the home's.
func (a *App) noteApart() {
	a.apart = map[music.Copy]music.Album{}
	for _, sh := range a.shelves {
		if !a.isApart(sh.name()) {
			continue
		}
		for _, x := range a.shelves {
			if x != sh && !sameServer(x.cfg, sh.cfg) {
				continue
			}
			for _, al := range sh.albums {
				a.apart[music.Copy{Library: x.name(), ID: al.ID}] = al
			}
		}
	}
}

func (a *App) underCursor() any {
	r, ok := a.focused().Current()
	if !ok {
		return nil
	}
	return dataOf(r)
}

// toTry returns the wish for the album of x, if it is kept apart.
func (a *App) toTry(x any) (newRow, bool) {
	var al music.Album
	ok := false
	switch x := x.(type) {
	case music.Album:
		for _, c := range x.Copies {
			if al, ok = a.apart[c]; !ok {
				return newRow{}, false // there is another copy
			}
		}
	case music.Track:
		al, ok = a.apart[albumOf(x)]
		if music.ArtistID(al.Artist) == music.ArtistID("Various Artists") {
			al.Artist = x.Artist
		}
	}
	if !ok || al.Title == "" {
		return newRow{}, false
	}
	return newRow{artist: al.Artist, title: al.Title, wish: suggest.Wish{Artist: al.Artist, Album: al.Title}}, true
}
