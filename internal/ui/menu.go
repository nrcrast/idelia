package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// menu lists what can be done with what is under the cursor, with the keys
// for it.
type menu struct {
	title string
	row   string // under the cursor when it was opened
	list  treelist.Model
	// plain is for a choice that isn't about a row and has no keys. back leads
	// to the one before, if any.
	plain bool
	back  func()
	leave func() tea.Cmd // when it is closed without a choice
	wide  int            // the columns that its rows need
	moved func(menuItem) // when the cursor is on another row
}

// menuItem is a line of the menu. Without a run function it does what its key
// does, so that the menu and the keys can't differ.
type menuItem struct {
	part, key, label string
	run              func() tea.Cmd
	change           func(by int) tea.Cmd // for a setting: to the next, or the one before
}

func (a *App) openMenu() tea.Cmd {
	m := &menu{title: "Actions", row: a.rowID()}
	var items []menuItem
	part := func(name string, more ...menuItem) {
		for _, x := range more {
			x.part = name
			items = append(items, x)
		}
	}
	n := len(a.marks.items)
	if n > 0 {
		marked := []menuItem{{key: "P", label: "add them to a playlist"}}
		if a.tab != tabQueue {
			marked = append(marked, menuItem{key: "a", label: "add them to Up next"}, menuItem{key: "A", label: "play them next"})
		}
		part(fmt.Sprintf("%d marked", n), append(marked, menuItem{key: "U", label: "take all marks away"})...)
	}
	if name, kind, own := a.itemMenu(); name != "" {
		m.title += " · " + name
		part(kind, own...)
	}
	part("This list", a.listMenu()...)
	part("Anywhere", a.anywhereMenu()...)

	m.list = treelist.New(func(r treelist.Row, w int) string {
		x := r.Data.(menuItem)
		name := ""
		if r.Group == 0 || items[r.Group-1].part != x.part {
			name = x.part
		}
		return " " + tint(r, a.theme.Muted, col(name, 12)) + "  " + tint(r, a.theme.Accent, col(shownKey(x.key), 6)) + "  " + tint(r, a.theme.Fg, col(x.label, max(w-1-12-2-6-2, 1)))
	})
	m.list.Flat = true
	gs := make([]treelist.Group, len(items))
	for i, x := range items {
		gs[i] = treelist.Group{ID: fmt.Sprint(i), Data: x}
		m.wide = max(m.wide, 1+12+2+6+2+runewidth.StringWidth(x.label)+1)
	}
	m.list.SetGroups(gs)
	a.menu = m
	return nil
}

func shownKey(k string) string {
	if k == "right" {
		return "→"
	}
	return k
}

func (a *App) rowID() string {
	r, _ := a.focused().Current()
	return r.ID
}

// itemMenu returns the name and kind of what is under the cursor, and what can
// be done with it.
func (a *App) itemMenu() (name, kind string, items []menuItem) {
	r, ok := a.focused().Current()
	if !ok {
		return "", "", nil
	}
	add := func(key, label string) { items = append(items, menuItem{key: key, label: label}) }
	// collect has what marks take over, and marking itself.
	collect := func(x any) {
		if len(a.marks.items) == 0 {
			if a.tab != tabQueue {
				add("a", "add to Up next")
				add("A", "play next")
			}
			if markKey(x) != "" {
				add("P", "add to a playlist")
			}
		}
		switch {
		case markKey(x) == "":
		case a.marks.has(x):
			add("m", "unmark")
		default:
			add("m", "mark")
		}
	}
	want := func(x any) {
		if _, ok := a.toTry(x); ok {
			add("w", "want the whole album: on the wishlist, or off it")
		}
	}
	album := func(t music.Track) {
		if al, ok := a.albumWith(t); ok {
			items = append(items, menuItem{label: "show its album, " + al.Title, run: func() tea.Cmd { return a.openArtist(music.ArtistID(al.Artist), al.ID) }})
		}
	}
	if h, ok := r.Data.(homeRow); ok && h.goOn {
		add("enter", "go on playing, or pause")
		if h.album.ID == "" {
			return "Continue", "Continue", items
		}
	}
	switch x := dataOf(r).(type) {
	case moreRows:
		add("enter", "show them")
		return "More", "More", items
	case music.Album:
		if len(items) == 0 {
			add("enter", "play")
		}
		if a.onAlbums() {
			add("right", "show its tracks")
		} else {
			add("right", "show it with the artist's other albums")
		}
		collect(x)
		want(x)
		if a.tab == tabHome { // S has everything there
			items = append(items, menuItem{label: "shuffle this album", run: func() tea.Cmd { return a.fetch(x, shuffleIt) }})
		} else {
			add("S", "shuffle")
		}
		add("R", "radio: music like "+x.Artist)
		if a.onAlbums() && a.artist.ID == "" {
			items = append(items, menuItem{label: "show all albums by " + x.Artist, run: func() tea.Cmd { return a.openArtist(music.ArtistID(x.Artist), "") }})
		}
		if a.onAlbums() && len(a.shown.Copies) > 1 {
			add("c", "use another copy of the album")
		}
		return x.Title, "Album", items
	case newRow:
		add("enter", "open in Qobuz, or play if it is there")
		add("w", "on the wishlist, or off it")
		if x.part != partWishes {
			add("y", "I know "+x.artist+" already")
			add("x", "not interested")
		}
		add("i", "why it is suggested")
		if a.tab == tabHome {
			items = append(items, menuItem{label: "show all new music", run: func() tea.Cmd { return a.changeTab(tabNew) }})
		}
		return x.artist, "New music", items
	case music.Station:
		add("enter", "play")
		add("x", "remove; asks again")
		return x.Name(), "Station", items
	case music.Artist:
		add("enter", "show the albums")
		add("S", "shuffle everything by the artist")
		add("R", "radio: music like "+x.Name)
		return x.Name, "Artist", items
	case music.Playlist:
		add("enter", "play")
		add("right", "show its tracks")
		collect(x)
		add("S", "shuffle")
		if !x.ReadOnly {
			add("e", "rename")
			add("D", "delete; asks first")
		}
		return x.Name, "Playlist", items
	case music.Track:
		defer want(x)
		defer func() { items = append(items, menuItem{key: "R", label: "radio: music like " + a.artistOf(x)}) }()
		switch {
		case a.tab == tabQueue:
			add("enter", "play from here")
			add("x", "remove from the queue")
			add("K", "move up")
			add("J", "move down")
			collect(x)
			album(x)
		case a.tab == tabPlaylists:
			add("enter", "play from here")
			collect(x)
			if p, _ := a.playlist(a.pl.open); !p.ReadOnly {
				add("x", "remove from the playlist")
				add("K", "move up")
				add("J", "move down")
			}
			album(x)
		case a.pane == paneTracks:
			add("enter", "play from here")
			collect(x)
			add("S", "shuffle the album")
			if len(a.shown.Copies) > 1 {
				add("c", "use another copy of the album")
			}
		default:
			add("enter", "play, and the rest of its album")
			collect(x)
			album(x)
		}
		return x.Title, "Track", items
	}
	return "", "", nil
}

// listMenu has what concerns the whole list.
func (a *App) listMenu() []menuItem {
	var items []menuItem
	add := func(key, label string) { items = append(items, menuItem{key: key, label: label}) }
	switch {
	case a.tab == tabHome:
		add("S", "shuffle everything")
		add("N", "new station: a genre and years")
	case a.tab == tabNew:
		add("t", "settings for new music")
		add("r", "ask the services again")
	case a.tab == tabPlaylists && a.pl.open == "":
		add("N", "new playlist")
	case a.tab == tabPlaylists:
		add("S", "shuffle the playlist")
		if a.pl.canUndo {
			add("u", "undo the last change")
		}
	case a.tab == tabQueue && a.queueList.Len() > 0:
		add("S", "shuffle the rest; Up next stays")
		add("X", "remove everything, which stops the music")
	case a.tab == tabAlbums:
		add("o", "change the order, now "+a.orderName())
	}
	if all := rowData(a.focused()); len(all) > 0 {
		if slices.ContainsFunc(all, func(x any) bool { return !a.marks.has(x) }) {
			add("M", "mark all")
		} else {
			add("M", "unmark all of it")
		}
	}
	switch a.tab {
	case tabQueue, tabNew:
	case tabHome, tabSearch:
		add("/", "search")
	default:
		add("/", "filter")
	}
	return items
}

func (a *App) anywhereMenu() []menuItem {
	repeat := strings.TrimPrefix(repeatName(a.player.State().Repeat), ", ")
	if repeat == "" {
		repeat = "off"
	}
	var items []menuItem
	if s := a.player.State(); s.Playing {
		items = append(items, menuItem{label: "go on with music like what plays (" + a.artistOf(s.Track) + ")", run: a.radioLikeThis})
	}
	if st := a.player.State().Mix.Station; st.Is() && !slices.Contains(a.o.Stations, st) {
		items = append(items, menuItem{label: "keep on Home: " + st.Name(), run: func() tea.Cmd {
			if cmd := a.keepStation(st); cmd != nil {
				return cmd
			}
			return a.say(st.Name()+" is on Home now", false)
		}})
	}
	if a.player.State().Count > 0 {
		items = append(items, menuItem{key: "T", label: "guitar tabs of what plays, in the browser"})
	}
	items = append(items, menuItem{key: "L", label: "change repeat, now " + repeat})
	if len(a.shelves) > 1 {
		items = append(items, menuItem{key: "v", label: "show another library, or all"})
	}
	return append(items, menuItem{key: "f", label: "find new music: make the server scan its files"}, menuItem{key: "r", label: "read the libraries again, without a scan"}, menuItem{key: "s", label: "settings"}, menuItem{key: "?", label: "all keys"})
}

// albumWith returns the album that a track is on.
func (a *App) albumWith(t music.Track) (music.Album, bool) {
	i := slices.IndexFunc(a.albums, func(al music.Album) bool { return slices.Contains(al.Copies, albumOf(t)) })
	if i < 0 {
		return music.Album{}, false
	}
	return a.albums[i], true
}

func (a *App) menuKey(msg tea.KeyMsg) tea.Cmd {
	if m := a.menu; m.moved != nil {
		defer func() {
			if r, ok := m.list.Current(); ok && a.menu == m {
				m.moved(r.Data.(menuItem))
			}
		}()
	}
	m := a.menu
	if r, ok := m.list.Current(); ok && r.Data.(menuItem).change != nil {
		switch msg.String() {
		case "enter", "right", "l", " ":
			return r.Data.(menuItem).change(1)
		case "left", "h":
			return r.Data.(menuItem).change(-1)
		}
	}
	switch k := msg.String(); k {
	case "esc", ".", "q", "left", "h":
		a.menu = nil
		if m.back != nil {
			m.back()
		}
		if m.leave != nil {
			return m.leave()
		}
	case "up", "k":
		m.list.Up()
	case "down", "j":
		m.list.Down()
	case "pgup":
		m.list.PageUp()
	case "pgdown":
		m.list.PageDown()
	case "home", "g":
		m.list.Top()
	case "end", "G":
		m.list.Bottom()
	case "enter":
		if r, ok := m.list.Current(); ok {
			return a.runMenu(r.Data.(menuItem))
		}
	case " ", "n", "p", "[", "]", "-", "+", "=": // playing goes on as everywhere
		a.menu = nil
		cmd := a.key(msg)
		a.menu = m
		return cmd
	default:
		if k == "l" {
			k = "right"
		}
		for _, r := range m.list.Rows() {
			if x := r.Data.(menuItem); !m.plain && x.key == k {
				return a.runMenu(x)
			}
		}
	}
	return nil
}

func (a *App) runMenu(x menuItem) tea.Cmd {
	m := a.menu
	a.menu, a.lastMenu = nil, m
	if !m.plain && a.rowID() != m.row {
		return a.say("The list has changed meanwhile; nothing was done", false)
	}
	if x.run != nil {
		return x.run()
	}
	if m.plain { // it only tells something
		a.menu = m
		return nil
	}
	switch x.key {
	case "enter":
		return a.key(tea.KeyMsg{Type: tea.KeyEnter})
	case "right":
		return a.key(tea.KeyMsg{Type: tea.KeyRight})
	}
	return a.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(x.key)})
}

func (a *App) menuView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	a.menu.list.SetHeight(max(ih, 1))
	counter := ""
	if a.menu.list.Len() > ih {
		counter = "↑↓ for more"
	}
	return panel.Render(a.theme, panel.Opts{Title: a.menu.title, Counter: counter, Focused: true, Thumb: thumb(&a.menu.list, 0), Width: w, Height: h}, a.menu.list.View(a.theme, iw, true))
}
