package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// tab is one of the main screens.
type tab int

const (
	tabAlbums tab = iota
	tabArtists
	tabSearch
	tabQueue
)

var tabNames = []string{"Albums", "Artists", "Search", "Queue"}

const (
	// typingPause is how long to wait for another key before searching.
	typingPause = 250 * time.Millisecond
	maxArtists  = 20
	maxAlbums   = 50
)

var orders = []struct {
	is   music.Order
	name string
}{
	{music.ByArtist, "by artist"},
	{music.ByTitle, "by title"},
	{music.ByYear, "newest first"},
	{music.ByAdded, "recently added"},
}

type (
	searchMsg struct{ seq int }
	foundMsg  struct {
		seq     int
		library string
		tracks  []music.Track
		err     error
	}
	// trackAlbumMsg has the album of a track that was found.
	trackAlbumMsg struct {
		seq    int
		tracks []music.Track
		at     int
	}
)

// search is the state of the search screen.
type search struct {
	seq     int
	text    string // searched for
	waiting map[string]bool
	tracks  map[string][]music.Track // by library
	failed  map[string]error
	playSeq int
}

// list returns the main list of the screen.
func (a *App) list() *treelist.Model {
	switch {
	case a.tab == tabArtists && a.artist.ID == "":
		return &a.artistList
	case a.tab == tabSearch:
		return &a.foundList
	case a.tab == tabQueue:
		return &a.queueList
	}
	return &a.albumList
}

// onAlbums reports whether the main list has albums, with tracks beside it.
func (a *App) onAlbums() bool { return a.list() == &a.albumList }

// changeTab goes to another screen.
func (a *App) changeTab(to tab) tea.Cmd {
	if a.typing {
		a.leaveInput()
	}
	if a.tab == tabAlbums && to != tabAlbums {
		if al, ok := a.album(); ok {
			a.albumWas = al.ID
		}
	}
	a.tab, a.pane, a.settings, a.help = to, paneAlbums, nil, false
	a.artist = music.Artist{}
	a.filter.SetValue("")
	a.refilter()
	switch to {
	case tabAlbums:
		a.albumList.Select(a.albumWas)
	case tabSearch:
		if a.query.Value() == "" {
			return a.type_()
		}
	case tabQueue:
		a.showQueue()
		a.queueList.Select(queueID(a.player.State().Index))
	}
	return a.moved()
}

// changeOrder lists albums in the next order.
func (a *App) changeOrder() tea.Cmd {
	at := max(slices.IndexFunc(orders, func(o struct {
		is   music.Order
		name string
	}) bool {
		return string(o.is) == a.o.Config.Order
	}), 0)
	c := a.o.Config
	next := orders[(at+1)%len(orders)]
	c.Order = string(next.is)
	_, cmd := a.save(c)
	a.o.Config = c // even if it won't be remembered
	a.refilter()
	a.albumList.Top()
	return tea.Batch(cmd, a.moved())
}

func (a *App) orderName() string {
	for _, o := range orders {
		if string(o.is) == a.o.Config.Order {
			return o.name
		}
	}
	return orders[0].name
}

// openArtist shows an artist's albums, with the cursor on one of them.
func (a *App) openArtist(id, album string) tea.Cmd {
	for _, ar := range music.Artists(a.albums) {
		if ar.ID != id {
			continue
		}
		if a.tab != tabArtists {
			a.changeTab(tabArtists)
			a.artistList.Select(id)
		}
		a.artist = ar
		a.filter.SetValue("")
		a.refilter()
		a.albumList.Top()
		a.albumList.Select(album)
		if album != "" {
			a.pane = paneTracks
		}
		return a.moved()
	}
	return nil
}

// closeArtist goes back to the list of artists.
func (a *App) closeArtist() {
	id := a.artist.ID
	a.artist = music.Artist{}
	a.filter.SetValue("")
	a.refilter()
	a.artistList.Select(id)
}

// Searching.

// queryTyped searches once no more is typed.
func (a *App) queryTyped() tea.Cmd {
	a.search.seq++
	seq := a.search.seq
	return tea.Tick(typingPause, func(time.Time) tea.Msg { return searchMsg{seq} })
}

// find searches all libraries shown, each at its own pace.
func (a *App) find() tea.Cmd {
	s := &a.search
	s.seq++
	s.text = strings.TrimSpace(a.query.Value())
	s.waiting, s.tracks, s.failed = map[string]bool{}, map[string][]music.Track{}, map[string]error{}
	a.foundList.Top()
	if music.Fold(s.text) == "" {
		a.showFound()
		return nil
	}
	var cmds []tea.Cmd
	for _, sh := range a.view() {
		s.waiting[sh.name()] = true
		seq, text, lib := s.seq, s.text, sh.lib
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			ts, err := lib.Search(ctx, text)
			return foundMsg{seq, lib.Name(), ts, err}
		})
	}
	a.showFound()
	return tea.Batch(cmds...)
}

func (a *App) gotFound(m foundMsg) {
	if m.seq != a.search.seq {
		return
	}
	delete(a.search.waiting, m.library)
	a.search.tracks[m.library] = m.tracks
	if m.err != nil {
		a.search.failed[m.library] = m.err
	}
	a.showFound()
}

// showFound lists what was found: artists and albums from the lists that are
// loaded anyway, and the tracks the libraries sent.
func (a *App) showFound() {
	words := strings.Fields(music.Fold(a.search.text))
	var gs []treelist.Group
	if len(words) > 0 {
		n := 0
		for _, ar := range music.Artists(a.albums) {
			if n < maxArtists && music.Matches(words, ar.Name) {
				gs = append(gs, treelist.Group{ID: "artist " + ar.ID, Data: ar})
				n++
			}
		}
		n = 0
		for _, al := range a.albums {
			if n < maxAlbums && music.Matches(words, al.Title, al.Artist) {
				gs = append(gs, treelist.Group{ID: "album " + al.ID, Data: al})
				n++
			}
		}
		for _, sh := range a.view() {
			for _, t := range a.search.tracks[sh.name()] {
				gs = append(gs, treelist.Group{ID: "track " + t.Library + " " + t.ID, Data: t})
			}
		}
	}
	top := a.foundList.AtTop()
	a.foundList.SetGroups(gs)
	if top { // results that arrive later don't move the cursor
		a.foundList.Top()
	}
}

// playFound plays a track that was found and the rest of its album.
func (a *App) playFound(t music.Track) tea.Cmd {
	a.search.playSeq++
	seq := a.search.playSeq
	var lib music.Library
	for _, sh := range a.shelves {
		if sh.name() == t.Library {
			lib = sh.lib
		}
	}
	return func() tea.Msg {
		if lib != nil {
			ts, err := lib.Tracks(context.Background(), t.AlbumID)
			at := slices.IndexFunc(ts, func(x music.Track) bool { return x.ID == t.ID })
			if err == nil && at >= 0 {
				return trackAlbumMsg{seq, ts, at}
			}
		}
		return trackAlbumMsg{seq, []music.Track{t}, 0} // better than nothing
	}
}

// The queue.

func queueID(i int) string { return fmt.Sprint(i) }

func (a *App) showQueue() {
	ts := a.player.Queue()
	gs := make([]treelist.Group, len(ts))
	for i, t := range ts {
		gs[i] = treelist.Group{ID: queueID(i), Data: t}
	}
	a.queueList.SetGroups(gs)
}

// queueKey deals with the keys that change the queue, and reports whether k
// is one.
func (a *App) queueKey(k string) (bool, tea.Cmd) {
	i := a.queueList.Cursor()
	if a.queueList.Len() == 0 {
		return false, nil
	}
	switch k {
	case "x", "delete":
		a.player.Remove(i)
	case "K", "shift+up":
		i = a.player.Move(i, -1)
	case "J", "shift+down":
		i = a.player.Move(i, 1)
	case "X":
		a.player.Clear()
		a.showQueue()
		return true, a.say("The queue is empty now", false)
	default:
		return false, nil
	}
	a.showQueue()
	if n := a.queueList.Len(); n > 0 {
		a.queueList.Select(queueID(min(i, n-1)))
	}
	return true, nil
}

// add puts what is under the cursor into the queue.
func (a *App) add(next bool) tea.Cmd {
	what := addLast
	if next {
		what = addNext
	}
	if a.onAlbums() && a.pane == paneAlbums {
		return a.withAlbum(what)
	}
	var data any
	if a.pane == paneTracks {
		if r, ok := a.trackList.Current(); ok {
			data = r.Data
		}
	} else if r, ok := a.list().Current(); ok {
		data = r.Data
	}
	switch x := data.(type) {
	case music.Track:
		return a.use([]music.Track{x}, what)
	case music.Album:
		return a.fetch(x, what)
	}
	return a.say("Only albums and tracks can be added to the queue", false)
}

// Drawing.

// tabs names the screens.
func (a *App) tabs(all bool) string {
	var out []string
	for i, n := range tabNames {
		text := fmt.Sprintf("%d %s", i+1, n)
		switch {
		case tab(i) == a.tab:
			out = append(out, lipgloss.NewStyle().Foreground(a.theme.SelectedFg).Background(a.theme.SelectedBg).Render(" "+text+" "))
		case all:
			out = append(out, a.fg(a.theme.Muted).Render(" "+text+" "))
		}
	}
	return strings.Join(out, "")
}

func (a *App) artistRow(r treelist.Row, w int) string {
	ar := r.Data.(music.Artist)
	where, whereW := a.where(ar.Libraries, w)
	return " " + col(ar.Name, max(w-1-2-10-whereW-1, 1)) + "  " + rcol(plural(ar.Albums, "album"), 10) + where + " "
}

func (a *App) foundRow(r treelist.Row, w int) string {
	kind, name, by := "", "", ""
	var in []string
	switch x := r.Data.(type) {
	case music.Artist:
		kind, name, by, in = "Artist", x.Name, plural(x.Albums, "album"), x.Libraries
	case music.Album:
		kind, name, by, in = "Album", x.Title, x.Artist, librariesOf(x)
	case music.Track:
		kind, name, by, in = "Track", x.Title, x.Artist+" · "+x.Album, []string{x.Library}
	}
	where, whereW := a.where(in, w)
	rest := max(w-1-6-2-2-whereW-1, 2)
	return " " + col(kind, 6) + "  " + col(name, rest/2) + "  " + col(by, rest-rest/2) + where + " "
}

func (a *App) queueRow(r treelist.Row, w int) string {
	t := r.Data.(music.Track)
	mark := "  "
	if s := a.player.State(); queueID(s.Index) == r.ID {
		mark = "▸ "
		if !s.Playing {
			mark = "▹ "
		}
	}
	where, whereW := a.where([]string{t.Library}, w)
	rest := max(w-2-2-2-7-whereW-1, 2)
	return mark + col(t.Title, rest/2) + "  " + col(t.Artist+" · "+t.Album, rest-rest/2) + "  " + rcol(clock(t.Length), 7) + where + " "
}

func librariesOf(al music.Album) []string {
	var in []string
	for _, c := range al.Copies {
		if !slices.Contains(in, c.Library) {
			in = append(in, c.Library)
		}
	}
	return in
}

// where is the column with the names of libraries, and its width. There is
// none with a single library.
func (a *App) where(in []string, w int) (string, int) {
	if len(a.shelves) < 2 || len(a.view()) < 2 && a.tab != tabQueue {
		return "", 0
	}
	need, one := -3, 0
	for _, sh := range a.shelves {
		n := lipgloss.Width(sh.name())
		need += 3 + n
		one = max(one, n)
	}
	if a.tab == tabQueue {
		need = one
	}
	n := min(need, w/3, 30)
	return "  " + col(strings.Join(in, " + "), n), n + 2
}

func (a *App) artistsView(w, h int) string {
	n, all := a.artistList.Len(), a.artistCount
	counter := plural(n, "artist")
	if n != all {
		counter = fmt.Sprintf("%d of %s", n, plural(all, "artist"))
	}
	return a.listView(w, h, "Artists", counter, "No artist matches.")
}

func (a *App) foundView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	s := a.search
	a.query.Width = max(iw-12, 1)
	top := a.fg(a.theme.Accent).Render(" Search: ") + a.query.View() + "\n"
	ih--
	counter := ""
	if s.text != "" {
		counter = plural(a.foundList.Len(), "result")
		if len(s.waiting) > 0 {
			counter += ", searching…"
		}
		for _, sh := range a.view() {
			if s.failed[sh.name()] != nil {
				counter += " · no tracks from " + sh.name()
			}
		}
	}
	var body string
	switch {
	case s.text == "":
		body = a.middle(iw, ih, a.theme.Muted, "Type to search for artists, albums and tracks.")
	case a.foundList.Len() == 0 && len(s.waiting) > 0:
		body = a.middle(iw, ih, a.theme.Muted, "Searching…")
	case a.foundList.Len() == 0 && len(s.failed) > 0:
		var why []string
		for _, sh := range a.view() {
			if err := s.failed[sh.name()]; err != nil {
				why = append(why, sh.name()+": "+err.Error())
			}
		}
		body = a.middle(iw, ih, a.theme.Error, strings.Join(why, "\n"))
	case a.foundList.Len() == 0:
		body = a.middle(iw, ih, a.theme.Muted, "Nothing found.")
	default:
		a.foundList.SetHeight(max(ih, 1))
		body = a.foundList.View(a.theme, iw, !a.typing)
	}
	return panel.Render(a.theme, panel.Opts{Title: "Search", Counter: counter, Focused: true, Width: w, Height: h}, top+body)
}

func (a *App) queueView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	n := a.queueList.Len()
	var length time.Duration
	for _, r := range a.queueList.Rows() {
		length += r.Data.(music.Track).Length
	}
	body := a.middle(iw, ih, a.theme.Muted, "The queue is empty.\n\nPress a on an album or a track to add it.")
	if n > 0 {
		a.queueList.SetHeight(max(ih, 1))
		body = a.queueList.View(a.theme, iw, true)
	}
	return panel.Render(a.theme, panel.Opts{Title: "Queue", Counter: plural(n, "track") + ", " + clock(length), Focused: true, Width: w, Height: h}, body)
}

// helpKeys are all keys, for the help screen.
var helpKeys = [][2]string{
	{"Playing", ""},
	{"space", "pause, or go on"},
	{"n  p", "next, previous"},
	{"[  ]", "10 seconds back, forward"},
	{"-  +", "quieter, louder"},
	{"", ""},
	{"Albums and tracks", ""},
	{"enter", "play it, and the rest of the album"},
	{"a  A", "add to the end of the queue, or play next"},
	{"→  ←", "to the tracks, and back"},
	{"c", "another copy of the album"},
	{"o", "order of the albums"},
	{"/", "filter; esc clears it"},
	{"", ""},
	{"Queue", ""},
	{"enter", "play from here"},
	{"J  K", "move down, up (or shift+↓ ↑)"},
	{"x  X", "remove, remove everything"},
	{"", ""},
	{"Everywhere", ""},
	{"1 2 3 4", "albums, artists, search, queue"},
	{"v", "next library, or all of them"},
	{"s", "settings and libraries"},
	{"r", "read the libraries again"},
	{"?", "this help"},
	{"q", "quit"},
}

func (a *App) helpView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	var lines []string
	for _, k := range helpKeys {
		if k[1] == "" {
			lines = append(lines, " "+a.fg(a.theme.Accent).Bold(true).Render(k[0]))
			continue
		}
		lines = append(lines, "   "+a.fg(a.theme.Fg).Render(col(k[0], 9))+a.fg(a.theme.Muted).Render(k[1]))
	}
	// In two columns if one is too short.
	if len(lines) > ih && iw >= 100 {
		half := (len(lines) + 1) / 2
		for half < len(lines) && helpKeys[half-1][0] != "" {
			half++
		}
		left := lipgloss.NewStyle().Width(iw / 2).Render(strings.Join(lines[:half], "\n"))
		lines = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Join(lines[half:], "\n")), "\n")
	}
	a.helpAt = min(a.helpAt, max(len(lines)-ih, 0))
	counter := ""
	if len(lines) > ih {
		counter = "↑↓ for more"
	}
	lines = lines[a.helpAt:min(a.helpAt+ih, len(lines))]
	return panel.Render(a.theme, panel.Opts{Title: "Keys", Counter: counter, Focused: true, Width: w, Height: h}, strings.Join(lines, "\n"))
}
