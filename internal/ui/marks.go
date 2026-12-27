package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// marksTime is how long reading the tracks of all marked albums may take.
const marksTime = 5 * time.Minute

// marks are albums and tracks chosen to do something with together, in the
// order they were marked. They stay when another list is shown.
type marks struct {
	items []any           // music.Album and music.Track
	keys  map[string]bool // of the items
	// whole has the copies of marked albums: their tracks are marked, too.
	whole map[music.Copy]bool
}

// markKey returns what an item is known by, or "" if it can't be marked.
func markKey(x any) string {
	switch x := x.(type) {
	case music.Album:
		return "album " + x.ID
	case music.Track:
		return "track " + x.Library + "\x00" + x.ID
	}
	return ""
}

func albumOf(t music.Track) music.Copy { return music.Copy{Library: t.Library, ID: t.AlbumID} }

func (m *marks) set(items []any) {
	m.items, m.keys, m.whole = items, map[string]bool{}, map[music.Copy]bool{}
	for _, x := range items {
		m.keys[markKey(x)] = true
		if al, ok := x.(music.Album); ok {
			for _, c := range al.Copies {
				m.whole[c] = true
			}
		}
	}
}

func (m *marks) has(x any) bool {
	if t, ok := x.(music.Track); ok && m.whole[albumOf(t)] {
		return true
	}
	return m.keys[markKey(x)]
}

// add marks more. A marked album takes the place of its tracks.
func (m *marks) add(more ...any) {
	items := slices.Clone(m.items)
	for _, x := range more {
		if m.has(x) {
			continue
		}
		if al, ok := x.(music.Album); ok {
			items = slices.DeleteFunc(items, func(y any) bool {
				t, ok := y.(music.Track)
				return ok && slices.Contains(al.Copies, albumOf(t))
			})
		}
		items = append(items, x)
	}
	m.set(items)
}

// remove takes marks away. The albums of tracks stay marked.
func (m *marks) remove(less ...any) {
	drop := map[string]bool{}
	for _, x := range less {
		drop[markKey(x)] = true
	}
	m.set(slices.DeleteFunc(slices.Clone(m.items), func(x any) bool { return drop[markKey(x)] }))
}

// open replaces the marked album of these tracks by the tracks.
func (m *marks) open(tracks []any) {
	in := map[music.Copy]bool{}
	for _, x := range tracks {
		in[albumOf(x.(music.Track))] = true
	}
	var items []any
	for _, x := range m.items {
		if al, ok := x.(music.Album); ok && slices.ContainsFunc(al.Copies, func(c music.Copy) bool { return in[c] }) {
			items = append(items, tracks...)
			continue
		}
		items = append(items, x)
	}
	m.set(items)
}

// describe says what there is, such as "2 albums and 1 track".
func describe(items []any) string {
	albums, tracks := 0, 0
	for _, x := range items {
		if _, ok := x.(music.Album); ok {
			albums++
		} else {
			tracks++
		}
	}
	switch {
	case tracks == 0:
		return plural(albums, "album")
	case albums == 0:
		return plural(tracks, "track")
	}
	return plural(albums, "album") + " and " + plural(tracks, "track")
}

// focused returns the list that has the cursor.
func (a *App) focused() *treelist.Model {
	if a.pane == paneTracks {
		return &a.trackList
	}
	return a.list()
}

// chosen returns what is marked, or else what is under the cursor.
func (a *App) chosen() []any {
	if len(a.marks.items) > 0 {
		return a.marks.items
	}
	if a.onAlbums() && a.pane == paneAlbums {
		if a.shown.ID == "" {
			return nil
		}
		return []any{a.shown}
	}
	if r, ok := a.focused().Current(); ok {
		if x := dataOf(r); markKey(x) != "" {
			return []any{x}
		}
	}
	return nil
}

// mark marks what is under the cursor, or takes the mark away, and goes on to
// the next row.
func (a *App) mark() tea.Cmd {
	list := a.focused()
	r, ok := list.Current()
	if !ok {
		return nil
	}
	x := dataOf(r)
	switch {
	case markKey(x) == "":
		return a.say("Only albums and tracks can be marked", false)
	case !a.marks.has(x):
		a.marks.add(x)
	case a.marks.keys[markKey(x)]:
		a.marks.remove(x)
	case list == &a.trackList: // a track of a marked album
		a.marks.open(rowData(list))
		a.marks.remove(x)
	default:
		return a.say("Its whole album is marked", false)
	}
	list.Down()
	return a.moved()
}

// markAll marks all of the list, or nothing of it if all is marked.
func (a *App) markAll() tea.Cmd {
	list := a.focused()
	all := rowData(list)
	if len(all) == 0 {
		return a.say("Only albums and tracks can be marked", false)
	}
	if slices.ContainsFunc(all, func(x any) bool { return !a.marks.has(x) }) {
		a.marks.add(all...)
		return nil
	}
	if list == &a.trackList {
		a.marks.open(all)
	}
	a.marks.remove(all...)
	return nil
}

// rowData returns the albums and tracks of a list.
func rowData(list *treelist.Model) []any {
	var out []any
	for _, r := range list.Rows() {
		if x := dataOf(r); markKey(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

func (a *App) unmark() tea.Cmd {
	a.marks.set(nil)
	return nil
}

// marksMsg has the tracks of what was marked.
type marksMsg struct {
	items  []any
	tracks []music.Track
	what   use
	err    error
}

// queueMarks adds all that is marked to the queue.
func (a *App) queueMarks(what use) tea.Cmd {
	items, libs, prefer := a.marks.items, a.libraries(), a.prefer()
	return tea.Batch(a.say("Reading "+describe(items)+"…", false), func() tea.Msg {
		ts, err := gather(items, func(ctx context.Context, x any) ([]music.Track, error) {
			if al, ok := x.(music.Album); ok {
				ts, _, err := music.Pick(ctx, libs, al.Copies, prefer)
				return ts, err
			}
			return []music.Track{x.(music.Track)}, nil
		})
		return marksMsg{items, ts, what, err}
	})
}

func (a *App) gotMarks(m marksMsg) tea.Cmd {
	if m.err != nil {
		return a.say("Nothing is added: "+m.err.Error(), true)
	}
	a.marks.remove(m.items...)
	return a.use(m.tracks, m.what)
}

// gather reads the tracks of several items, a few at a time, and returns them
// in the items' order.
func gather(items []any, read func(context.Context, any) ([]music.Track, error)) ([]music.Track, error) {
	ctx, cancel := context.WithTimeout(context.Background(), marksTime)
	defer cancel()
	parts, errs := make([][]music.Track, len(items)), make([]error, len(items))
	var wg sync.WaitGroup
	next := make(chan int)
	for range 4 {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() != nil {
					errs[i] = ctx.Err()
					continue
				}
				if parts[i], errs[i] = read(ctx, items[i]); errs[i] != nil {
					cancel() // the rest isn't needed
				}
			}
		})
	}
	for i := range items {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, err := range errs { // the first real one, not what it caused
		if err != nil && !errors.Is(err, context.Canceled) {
			return nil, err
		}
	}
	return slices.Concat(parts...), errors.Join(errs...)
}

// onServer returns how to read the tracks of an album or a track from l, or
// nil if l doesn't have it.
func (a *App) onServer(l music.Library, x any) func(context.Context) ([]music.Track, error) {
	switch x := x.(type) {
	case music.Album:
		for _, c := range x.Copies {
			if a.together(c.Library, l.Name()) {
				return func(ctx context.Context) ([]music.Track, error) { return l.Tracks(ctx, c.ID) }
			}
		}
	case music.Track:
		if a.together(x.Library, l.Name()) {
			return func(context.Context) ([]music.Track, error) { return []music.Track{x}, nil }
		}
		for _, c := range a.twins[albumOf(x)] {
			if a.together(c.Library, l.Name()) {
				return func(ctx context.Context) ([]music.Track, error) {
					ts, err := l.Tracks(ctx, c.ID)
					if err != nil {
						return nil, err
					}
					if i := music.SameTrack(x, ts); i >= 0 {
						return ts[i : i+1], nil
					}
					return nil, fmt.Errorf("%s doesn't have the track %s", l.Name(), x.Title)
				}
			}
		}
	}
	return nil
}
