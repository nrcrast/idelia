package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/music"
)

const (
	// checkEvery is how often servers are asked whether their music changed.
	checkEvery = time.Minute
	checkTime  = 50 * time.Second // for the answer, and for the new list
)

// changer is a library on a server that can tell whether it has scanned its
// files since the last time.
type changer interface {
	// LastScan returns something that differs after each scan, or "" while one
	// runs.
	LastScan(ctx context.Context) (string, error)
}

type (
	checkMsg struct{}
	// checkedScanMsg has the new list of a library if there was a scan.
	checkedScanMsg struct {
		shelf  *shelf
		gen    int
		scan   string
		albums []music.Album
		isNew  bool // albums is the new list
	}
)

func (a *App) checkLater() tea.Cmd {
	every := a.o.CheckEvery
	if every == 0 {
		every = checkEvery
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return checkMsg{} })
}

// check asks each server whether it has scanned its files, and if so reads its
// albums again in the background. The first time it only notes the last scan.
func (a *App) check() tea.Cmd {
	var cmds []tea.Cmd
	for _, sh := range a.shelves {
		l, ok := sh.lib.(changer)
		if !ok || sh.checking || sh.scanning || sh.loading && sh.scan != "" {
			continue
		}
		sh.checking = true
		gen, was, failed := sh.gen, sh.scan, sh.err != nil
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), checkTime)
			defer cancel()
			m := checkedScanMsg{shelf: sh, gen: gen, scan: was}
			now, err := l.LastScan(ctx)
			if err != nil || now == "" || now == was && !failed {
				return m
			}
			if was != "" || failed {
				if err := sh.lib.Albums(ctx, func(as []music.Album) { m.albums = as }); err != nil {
					return m // the next time, maybe
				}
				m.isNew = true
			}
			m.scan = now
			return m
		})
	}
	return tea.Batch(cmds...)
}

// unsure is a last scan that may have been before or after the albums were
// read. It differs from any other, so that they are read again.
const unsure = "?"

// noted keeps what is known about scans. An answer that comes after the albums
// may be about a scan that they don't have yet.
func (sh *shelf) noted(m checkedScanMsg) {
	sh.checking = false
	if sh.scan == "" && m.scan != "" && !sh.loading && !m.isNew {
		m.scan = unsure
	}
	sh.scan = m.scan
}

// checked shows what a scan brought, and leaves everything else where it is.
func (a *App) checked(m checkedScanMsg) tea.Cmd {
	sh := m.shelf
	if m.gen != sh.gen || !slices.Contains(a.shelves, sh) {
		sh.checking = false
		return nil // it was read again, or removed, meanwhile
	}
	sh.noted(m)
	if !m.isNew {
		return nil
	}
	var news []music.Album
	if sh.err == nil {
		known := map[string]bool{}
		for _, al := range sh.albums {
			known[al.ID] = true
		}
		for _, al := range m.albums {
			if !known[al.ID] {
				news = append(news, al)
			}
		}
	}
	sh.albums, sh.err = m.albums, nil

	// Tracks may have changed, too. Those shown stay until the new ones come.
	shown := a.trackKey(a.shown)
	for k := range a.tracks {
		if k != shown {
			delete(a.tracks, k)
		}
	}
	a.arrange()
	cmds := []tea.Cmd{a.moved(), a.settled()}
	if a.shown.ID != "" && !a.asked[a.trackKey(a.shown)] {
		cmds = append(cmds, a.read(a.shown))
	}
	if a.tab == tabPlaylists {
		cmds = append(cmds, a.loadPlaylists(sh.name()))
	}
	switch len(news) {
	case 0:
	case 1:
		cmds = append(cmds, a.say(fmt.Sprintf("New in %s: %s by %s", sh.name(), news[0].Title, news[0].Artist), false))
	default:
		cmds = append(cmds, a.say(sh.name()+" has "+newAlbums(len(news)), false))
	}
	return tea.Batch(cmds...)
}

func newAlbums(n int) string { return strings.Replace(plural(n, "album"), " ", " new ", 1) }
