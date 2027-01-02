package ui

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// tab is one of the main screens.
type tab int

const (
	tabHome tab = iota
	tabAlbums
	tabArtists
	tabPlaylists
	tabSearch
	tabQueue
	tabSuggestions
)

var tabNames = []string{"Home", "Albums", "Artists", "Playlists", "Search", "Playing", "Suggestions"}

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
	{music.ByChanged, "recently changed"},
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
		err    error // some can't be read
	}
)

// search is the state of the search screen.
type search struct {
	seq     int
	text    string // searched for
	waiting map[string]bool
	tracks  map[string][]music.Track // by library
	failed  map[string]error
}

// list returns the main list of the screen.
func (a *App) list() *treelist.Model {
	switch {
	case a.tab == tabHome:
		return &a.homeList
	case a.tab == tabArtists && a.artist.ID == "":
		return &a.artistList
	case a.tab == tabPlaylists && a.pl.open != "":
		return &a.plTracks
	case a.tab == tabPlaylists:
		return &a.plList
	case a.tab == tabSearch:
		return &a.foundList
	case a.tab == tabQueue:
		return &a.queueList
	case a.tab == tabSuggestions:
		return &a.newList
	}
	return &a.albumList
}

// onAlbums reports whether the main list has albums, with tracks beside it.
func (a *App) onAlbums() bool { return a.list() == &a.albumList }

// under returns the album, artist or track under the cursor of the main list,
// or nil.
func (a *App) under() any {
	r, ok := a.list().Current()
	if !ok {
		return nil
	}
	return dataOf(r)
}

// dataOf returns the album, artist, playlist or track of a row, or nil.
func dataOf(r treelist.Row) any {
	if h, ok := r.Data.(homeRow); ok {
		switch {
		case h.fresh != nil:
			return *h.fresh
		case h.isNew:
			return newStation{}
		case h.station.Is():
			return h.station
		}
		if h.more != "" {
			return moreRows{}
		}
		if h.album.ID == "" {
			return nil
		}
		return h.album
	}
	if t, ok := r.Data.(playlistRow); ok {
		return t.Track
	}
	return r.Data
}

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
	if a.tab == tabHome && to != tabHome && a.homeAll != nil {
		a.homeAll = nil
		a.showHome()
	}
	if to == tabSearch && a.tab != tabSearch {
		a.tabWas = a.tab
	}
	a.tab, a.pane, a.settings, a.help = to, paneAlbums, nil, false
	a.artist = music.Artist{}
	a.pl.open, a.pl.confirm = "", ""
	a.filter.SetValue("")
	a.refilter()
	switch to {
	case tabPlaylists:
		return a.loadPlaylists(a.viewNames()...)
	case tabHome:
		a.pick()
		a.showHome()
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
// headOnce leaves a heading only above the first of the groups that have it.
func headOnce(gs []treelist.Group) []treelist.Group {
	was := ""
	for i := range gs {
		if h := gs[i].Heading; h == was {
			gs[i].Heading = ""
		} else {
			was = h
		}
	}
	return gs
}

func (a *App) showFound() {
	words := strings.Fields(music.Fold(a.search.text))
	var gs []treelist.Group
	if len(words) > 0 {
		artists := closest(music.Artists(a.albums), maxArtists, words, func(ar music.Artist) []string { return []string{ar.Name} })
		for _, ar := range artists {
			gs = append(gs, treelist.Group{ID: "artist " + ar.ID, Data: ar, Heading: "Artists"})
		}
		albums := closest(a.albums, maxAlbums, words, func(al music.Album) []string { return []string{al.Title, al.Artist} })
		for _, al := range albums {
			gs = append(gs, treelist.Group{ID: "album " + al.ID, Data: al, Heading: "Albums"})
		}
		for _, sh := range a.view() {
			for _, t := range a.search.tracks[sh.name()] {
				gs = append(gs, treelist.Group{ID: "track " + t.Library + " " + t.ID, Data: t, Heading: "Tracks"})
			}
		}
	}
	top := a.foundList.AtTop()
	a.foundList.SetGroups(headOnce(gs))
	if top { // results that arrive later don't move the cursor
		a.foundList.Top()
	}
}

// closest returns up to n of a list that match the words by one of their names
// or by all together, the best ones first.
func closest[T any](list []T, n int, words []string, names func(T) []string) []T {
	var found [4][]T
	for _, x := range list {
		ns := names(x)
		if !music.Matches(words, ns...) {
			continue
		}
		best := 3
		for _, name := range ns {
			best = min(best, music.Closeness(words, name))
		}
		found[best] = append(found[best], x)
	}
	out := slices.Concat(found[:]...)
	return out[:min(len(out), n)]
}

// playFound plays a track that was found and the rest of its album.
func (a *App) playFound(t music.Track) tea.Cmd {
	seq := a.newWish()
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
				return trackAlbumMsg{seq, ts, at, nil}
			}
		}
		return trackAlbumMsg{seq, []music.Track{t}, 0, nil} // better than nothing
	}
}

// The queue.

func queueID(i int) string { return fmt.Sprint(i) }

func (a *App) showQueue() {
	ts := a.player.Queue()
	s := a.player.State()
	a.queueParts = [2]int{s.NextFrom, s.NextTo}
	var in []string
	for _, t := range ts {
		in = append(in, t.Library)
	}
	a.usualInQueue = usual(in)
	gs := make([]treelist.Group, len(ts))
	for i, t := range ts {
		gs[i] = treelist.Group{ID: queueID(i), Data: t}
		if s.NextFrom < s.NextTo {
			switch i {
			case s.NextFrom:
				gs[i].Heading = "Up next"
			case s.NextTo:
				gs[i].Heading = "Then"
			}
		}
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
	if len(a.marks.items) > 0 {
		return a.queueMarks(what)
	}
	if a.onAlbums() && a.pane == paneAlbums {
		return a.withAlbum(what)
	}
	var data any
	if a.pane == paneTracks {
		if r, ok := a.trackList.Current(); ok {
			data = r.Data
		}
	} else {
		data = a.under()
	}
	switch x := data.(type) {
	case music.Track:
		return a.use([]music.Track{x}, what)
	case music.Album:
		return a.fetch(x, what)
	case music.Playlist:
		return a.usePlaylist(playlistKey(x), what)
	}
	return a.say("Only albums, playlists and tracks can be added to the queue", false)
}

// Drawing.

// tabs names the screens, or only the current one beside the others' numbers.
func (a *App) tabs(all bool) string {
	var out []string
	for i, n := range tabNames {
		text := fmt.Sprintf("%d %s", i+1, n)
		switch {
		case tab(i) == a.tab:
			out = append(out, lipgloss.NewStyle().Foreground(a.theme.SelectedFg).Background(a.theme.SelectedBg).Render(" "+text+" "))
		case all:
			out = append(out, a.fg(a.theme.Muted).Render(" "+text+" "))
		default:
			out = append(out, a.fg(a.theme.Muted).Render(fmt.Sprintf(" %d ", i+1)))
		}
	}
	return strings.Join(out, "")
}

// closeTabs names all screens with one space between them, for little room.
func (a *App) closeTabs() string {
	out := ""
	for i, n := range tabNames {
		text := fmt.Sprintf("%d %s", i+1, n)
		if tab(i) == a.tab {
			out = strings.TrimSuffix(out, " ") + lipgloss.NewStyle().Foreground(a.theme.SelectedFg).Background(a.theme.SelectedBg).Render(" "+text+" ") + " "
			continue
		}
		if i == 0 {
			out = " "
		}
		out += a.fg(a.theme.Muted).Render(text) + " "
	}
	return out
}

func (a *App) artistRow(r treelist.Row, w int) string {
	ar := r.Data.(music.Artist)
	return " " + a.withPlace(r, a.theme.Fg, ar.Name, ar.Libraries, max(w-1-2-10-1, 1)) + "  " + tint(r, a.theme.Muted, rcol(plural(ar.Albums, "album"), 10)) + " "
}

func (a *App) foundRow(r treelist.Row, w int) string {
	name, by := "", ""
	var in []string
	switch x := r.Data.(type) {
	case music.Artist:
		name, by, in = x.Name, plural(x.Albums, "album"), x.Libraries
	case music.Album:
		name, by, in = x.Title, x.Artist, librariesOf(x)
	case music.Track:
		name, by, in = x.Title, x.Artist+" · "+x.Album, []string{x.Library}
	}
	rest := max(w-1-2-1, 2)
	return " " + tint(r, a.theme.Fg, col(name, rest/2)) + "  " + a.withPlace(r, a.theme.Soft, by, in, rest-rest/2) + " "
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
	rest := max(w-2-2-2-7-1, 2)
	c := a.theme.Fg
	if strings.HasPrefix(mark, "▸") {
		c = a.theme.Accent
	}
	return tint(r, a.theme.Accent, mark) + tint(r, c, col(t.Title, rest/2)) + "  " + a.withPlace(r, a.theme.Soft, t.Artist+" · "+t.Album, []string{t.Library}, rest-rest/2) + "  " + tint(r, a.theme.Muted, rcol(clock(t.Length), 7)) + " "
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

// usual returns the place that nearly all of a list have, or "": naming it on
// every row would tell nothing.
func usual(places []string) string {
	n := map[string]int{}
	for _, p := range places {
		n[p]++
		if n[p]*5 >= len(places)*4 {
			return p
		}
	}
	return ""
}

func place(in []string) string { return strings.Join(in, " + ") }

// withPlace fits text into w cells, with the names of the libraries at the
// end if they tell something: there are several, and it isn't where nearly
// everything is.
func (a *App) withPlace(r treelist.Row, c color.Color, text string, in []string, w int) string {
	where, common := place(in), a.usual
	if a.tab == tabQueue {
		common = a.usualInQueue
	}
	if len(a.shelves) < 2 || len(a.view()) < 2 && a.tab != tabQueue || where == common {
		return tint(r, c, col(text, w))
	}
	room := w - min(lipgloss.Width(text), w/2) - 2 // half of it, or what the text leaves
	where = ansi.Truncate(where, max(room, 1), "…")
	return tint(r, c, col(text, w-lipgloss.Width(where)-2)) + "  " + tint(r, a.theme.Muted, where)
}

func (a *App) artistsView(w, h int) string {
	n, all := a.artistList.Len(), a.artistCount
	counter := plural(n, "artist")
	if n != all {
		counter = fmt.Sprintf("%d of %s", n, plural(all, "artist"))
	}
	if w < bothPanes {
		return a.listView(w, h, "Artists", counter, "No artist matches.")
	}
	left := w * 45 / 100
	return lipgloss.JoinHorizontal(lipgloss.Top, a.listView(left, h, "Artists", counter, "No artist matches."), a.artistPeek(w-left, h))
}

// artistPeek shows the albums of the artist under the cursor.
func (a *App) artistPeek(w, h int) string {
	iw, ih := panel.Inner(w, h)
	r, ok := a.artistList.Current()
	if !ok {
		return panel.Render(a.theme, panel.Opts{Title: "Albums", Width: w, Height: h}, "")
	}
	ar := r.Data.(music.Artist)
	if a.peek.of != ar.ID {
		a.peek.of, a.peek.albums = ar.ID, nil
		for _, al := range a.albums {
			if music.ArtistID(al.Artist) == ar.ID {
				a.peek.albums = append(a.peek.albums, al)
			}
		}
	}
	var lines []string
	for i, al := range a.peek.albums {
		if left := len(a.peek.albums) - i; i == ih-1 && left > 1 {
			lines = append(lines, a.fg(a.theme.Muted).Render(fmt.Sprintf(" … %d more", left)))
			break
		}
		year := ""
		if al.Year > 0 {
			year = fmt.Sprint(al.Year)
		}
		lines = append(lines, " "+a.fg(a.theme.Fg).Render(col(al.Title, max(iw-1-2-4-2-9-1, 1)))+"  "+a.fg(a.theme.Muted).Render(col(year, 4)+"  "+rcol(plural(al.Tracks, "track"), 9)))
	}
	return panel.Render(a.theme, panel.Opts{Title: ar.Name, Counter: plural(ar.Albums, "album"), Width: w, Height: h}, strings.Join(lines, "\n"))
}

func (a *App) foundView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	s := a.search
	a.query.SetWidth(max(iw-12, 1))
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
		body = a.foundList.View(a.theme, iw, !a.typing && !a.covered())
	}
	return panel.Render(a.theme, panel.Opts{Title: "Search", Counter: counter, Focused: !a.covered(), Thumb: thumb(&a.foundList, 1), Width: w, Height: h}, top+body)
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
		body = a.queueList.View(a.theme, iw, !a.covered())
	}
	counter := plural(n, "track") + ", " + clock(length)
	if len(a.player.State().Mix.Libraries) > 0 {
		counter += ", more will follow"
	}
	counter += repeatName(a.player.State().Repeat)
	if next := a.queueParts[1] - a.queueParts[0]; next > 0 && n > 0 {
		counter += fmt.Sprintf(", %d up next", next)
	}
	notice, colour := "", a.theme.Fg
	if a.playArea().on { // else it is in the panel below
		if notice = a.notice; a.isErr {
			colour = a.theme.Error
		}
	}
	return panel.Render(a.theme, panel.Opts{Title: "Queue", Counter: counter, Focused: !a.covered(), Thumb: thumb(&a.queueList, 0), Width: w, Height: h, Footer: notice, FooterColor: colour}, body)
}

// helpKeys are all keys, for the help screen.
var helpKeys = [][2]string{
	{"Playing", ""},
	{"space", "pause, or go on"},
	{"n  p", "next, previous"},
	{"[  ]", "10 seconds back, forward"},
	{"-  +", "quieter, louder"},
	{"L", "repeat the queue, the track, or nothing"},
	{"T", "guitar tabs of what plays, in the browser"},
	{"", ""},
	{".", "menu of all that can be done with the selected item"},
	{"", ""},
	{"Albums and tracks", ""},
	{"enter", "play it, and the rest of the album"},
	{"a  A", "add to Up next: at its end, or first"},
	{"→  ←", "to the tracks, and back (or tab)"},
	{"S", "shuffle the album, artist or playlist; on Home, everything"},
	{"R", "radio: music like it, without an end"},
	{"N", "new station: a genre and years (on Home)"},
	{"x", "remove a station (on Home)"},
	{"w", "suggestions, and libraries kept apart: album on the wishlist, or off it"},
	{"y", "suggestions: I know that artist already"},
	{"x", "suggestions: not interested"},
	{"i", "suggestions: why it is suggested"},
	{"t", "suggestions: settings (on that screen)"},
	{"u", "suggestions: take back the last answer"},
	{"P", "add to a playlist"},
	{"m  M", "mark this one, all of the list; again: unmark"},
	{"", "a, A and P then add everything marked"},
	{"U", "take all marks away"},
	{"c", "another copy of the album"},
	{"o", "order of the albums"},
	{"/", "filter; esc clears it"},
	{"", ""},
	{"Playlists", ""},
	{"enter", "play it; → shows its tracks"},
	{"N  e  D", "new, rename, delete"},
	{"J  K  x", "in one: move down, up, remove"},
	{"u", "undo the last change"},
	{"", ""},
	{"Search", ""},
	{"tab", "from the field to the results, and back"},
	{"esc", "to the results, then to the screen before"},
	{"", ""},
	{"Queue", ""},
	{"", "Up next is what you added; it plays before the rest"},
	{"enter", "play from here"},
	{"tab", "lyrics of what plays, and back"},
	{"S", "shuffle the rest"},
	{"J  K", "move down, up (or shift+↓ ↑)"},
	{"x  X", "remove, remove everything"},
	{"", ""},
	{"Everywhere", ""},
	{"↑↓ PgUp PgDn", "move; g and G go to the start and end"},
	{"1 to 7", "the screens named at the top"},
	{"v", "next library, or all of them"},
	{"s", "settings and libraries"},
	{"f", "scan for new files"},
	{"r", "read the libraries again, without a scan"},
	{"?", "this help"},
	{"q", "quit"},
}

// helpColumn renders part of the keys in a width; long texts go on below.
func (a *App) helpColumn(keys [][2]string, w int) []string {
	const left = 3 + 14
	var lines []string
	for _, k := range keys {
		if k[1] == "" {
			lines = append(lines, " "+a.fg(a.theme.Accent).Bold(true).Render(k[0]))
			continue
		}
		for i, l := range strings.Split(ansi.Wrap(k[1], max(w-left-1, 10), ""), "\n") {
			if i > 0 {
				k[0] = ""
			}
			lines = append(lines, "   "+a.fg(a.theme.Fg).Render(col(k[0], left-3))+a.fg(a.theme.Muted).Render(l))
		}
	}
	return lines
}

func (a *App) helpView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	head := []string{" " + a.fg(a.theme.Accent).Bold(true).Render("Documentation") + a.fg(a.theme.Fg).Render("  "+docsAt) +
		a.fg(a.theme.Muted).Render("  enter opens it"), ""}
	lines := a.helpColumn(helpKeys, iw)
	// In two columns if one is too short.
	if len(head)+len(lines) > ih && iw >= 100 {
		half := len(helpKeys) / 2
		for half < len(helpKeys) && helpKeys[half-1] != [2]string{} {
			half++
		}
		left := strings.Join(a.helpColumn(helpKeys[:half], iw/2), "\n")
		right := strings.Join(a.helpColumn(helpKeys[half:], iw-iw/2), "\n")
		lines = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(iw/2).Render(left), right), "\n")
	}
	lines = append(head, lines...)
	a.helpAt = min(a.helpAt, max(len(lines)-ih, 0))
	counter := ""
	if len(lines) > ih {
		counter = "↑↓ for more"
	}
	lines = lines[a.helpAt:min(a.helpAt+ih, len(lines))]
	return panel.Render(a.theme, panel.Opts{Title: "Keys", Counter: counter, Focused: true, Width: w, Height: h}, strings.Join(lines, "\n"))
}
