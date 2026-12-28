package ui

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/radio"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

// newStation is the row on Home that makes one.
type newStation struct{}

// stationAlbums returns the albums shown that a station of a genre plays.
func (a *App) stationAlbums(s music.Station) []music.Album {
	if a.genres == nil {
		a.genres = music.Genres(a.albums)
	}
	var out []music.Album
	for _, al := range a.albums {
		if s.Has(al, a.genres[al.ID]) {
			out = append(out, al)
		}
	}
	return out
}

func countStation(as []music.Album) string {
	if len(as) == 0 {
		return "no albums"
	}
	who := map[string]bool{}
	for _, al := range as {
		who[music.ArtistID(al.Artist)] = true
	}
	return plural(len(as), "album") + " by " + plural(len(who), "artist")
}

// stationRows are the stations on Home, and what makes a new one.
func (a *App) stationRows() []homeRow {
	if len(a.albums) == 0 {
		return nil
	}
	if a.stationNotes == nil {
		a.stationNotes = map[music.Station]string{}
	}
	var out []homeRow
	for _, s := range a.o.Stations {
		note, ok := a.stationNotes[s]
		if !ok {
			note = "music like this artist"
			if s.Genre != "" {
				note = countStation(a.stationAlbums(s))
			}
			a.stationNotes[s] = note
		}
		out = append(out, homeRow{part: "Stations", station: s, note: note})
	}
	return append(out, homeRow{part: "Stations", isNew: true, note: "a genre and years"})
}

// playStation starts a station.
func (a *App) playStation(s music.Station) tea.Cmd {
	if s.Like == "" {
		a.newWish()
		n := max(a.batch(), a.ahead()+1)
		return tea.Batch(a.say("Starting "+s.Name()+"…", false), a.drawStation(a.viewNames(), s, n, true, nil))
	}
	as := a.albumsBy(music.ArtistID(s.Like))
	if len(as) == 0 {
		return a.say("There is nothing by "+s.Like+" in the libraries shown", true)
	}
	return a.radioOf(as, s.Like)
}

// albumsBy returns the albums shown of an artist.
func (a *App) albumsBy(id string) []music.Album {
	var as []music.Album
	for _, al := range a.albums {
		if music.ArtistID(al.Artist) == id {
			as = append(as, al)
		}
	}
	return as
}

// keepStation puts a station on Home, first.
func (a *App) keepStation(s music.Station) tea.Cmd {
	if slices.Contains(a.o.Stations, s) {
		return nil
	}
	return tea.Batch(a.saveStations(append([]music.Station{s}, a.o.Stations...)), a.syncLater())
}

func (a *App) saveStations(ss []music.Station) tea.Cmd {
	var cmd tea.Cmd
	if a.o.SaveStations != nil {
		if err := a.o.SaveStations(ss); err != nil {
			cmd = a.say("The stations can't be saved: "+err.Error(), true)
		}
	}
	a.o.Stations = ss // even if they won't be remembered
	a.showHome()
	return cmd
}

// removeStation takes the station under the cursor off Home, when asked twice.
func (a *App) removeStation() tea.Cmd {
	s, ok := a.under().(music.Station)
	if !ok {
		return nil
	}
	if a.dropping != s {
		a.dropping = s
		return a.say("Press x again to remove the station "+s.Name(), false)
	}
	a.dropping = music.Station{}
	if cmd := a.saveStations(slices.DeleteFunc(slices.Clone(a.o.Stations), func(x music.Station) bool { return x == s })); cmd != nil {
		return cmd
	}
	return tea.Batch(a.say("The station "+s.Name()+" is removed", false), a.syncLater())
}

// choose shows a menu without keys.
func (a *App) choose(title string, items []menuItem, back func()) {
	m := &menu{title: title, plain: true, back: back}
	m.list = treelist.New(func(r treelist.Row, w int) string {
		x := r.Data.(menuItem)
		return " " + tint(r, a.theme.Fg, col(x.label, 28)) + "  " + tint(r, a.theme.Soft, col(x.part, max(w-1-28-2, 1)))
	})
	m.list.Flat = true
	gs := make([]treelist.Group, len(items))
	for i, x := range items {
		gs[i] = treelist.Group{ID: fmt.Sprint(i), Data: x}
		m.wide = max(m.wide, 1+28+2+runewidth.StringWidth(x.part)+1)
	}
	m.list.SetGroups(gs)
	a.menu = m
}

// askStation asks for the genre of a new station, then for its years.
func (a *App) askStation() tea.Cmd {
	if len(a.albums) == 0 {
		return a.say("The albums aren't loaded yet", false)
	}
	type choice struct {
		name string
		as   []music.Album
	}
	var cs []choice
	for _, g := range music.GenreNames() {
		if as := a.stationAlbums(music.Station{Genre: g}); len(as) > 0 {
			cs = append(cs, choice{g, as})
		}
	}
	slices.SortStableFunc(cs, func(x, y choice) int { return cmp.Compare(len(y.as), len(x.as)) })
	cs = append([]choice{{music.AnyGenre, a.stationAlbums(music.Station{Genre: music.AnyGenre})}}, cs...)
	var items []menuItem
	for _, c := range cs {
		items = append(items, menuItem{label: c.name, part: countStation(c.as), run: func() tea.Cmd { return a.askYears(c.name) }})
	}
	a.choose("New station · which genre?", items, nil)
	return nil
}

func (a *App) askYears(genre string) tea.Cmd {
	// Back leads to the genres, where the cursor was.
	at := a.lastMenu
	start := func(s music.Station) tea.Cmd { return tea.Batch(a.keepStation(s), a.playStation(s)) }
	all := a.stationAlbums(music.Station{Genre: genre})
	items := []menuItem{{label: "Any time", part: countStation(all), run: func() tea.Cmd { return start(music.Station{Genre: genre}) }}}
	var decades []int
	for _, al := range all {
		if d := al.Year / 10 * 10; d > 0 && !slices.Contains(decades, d) {
			decades = append(decades, d)
		}
	}
	slices.Sort(decades)
	for _, d := range decades {
		s := music.Station{Genre: genre, From: d, To: d + 9}
		items = append(items, menuItem{label: fmt.Sprintf("%ds", d), part: countStation(a.stationAlbums(s)), run: func() tea.Cmd { return start(s) }})
	}
	if len(decades) > 0 {
		items = append(items, menuItem{label: "Other years…", run: func() tea.Cmd { return a.typeYears(genre, start) }})
	}
	a.choose("New station · "+genre+" from when?", items, func() { a.menu = at })
	return nil
}

func (a *App) typeYears(genre string, start func(music.Station) tea.Cmd) tea.Cmd {
	parse := func(text string) (music.Station, string) {
		from, to, ok := music.ParseYears(text)
		if !ok {
			return music.Station{}, "Such as 1978-1986, 1990- or 80s"
		}
		s := music.Station{Genre: genre, From: from, To: to}
		as := a.stationAlbums(s)
		if len(as) == 0 {
			return music.Station{}, "There is nothing from " + s.Years()
		}
		return s, countStation(as)
	}
	cmd := a.askName("New station · "+genre, "", func(text string) tea.Cmd { s, _ := parse(text); return start(s) })
	a.prompt.label = "Years: "
	a.prompt.note = func(text string) (string, bool) { s, note := parse(text); return note, s.Is() }
	return cmd
}

// weigh returns the artists of a genre's albums. Those with much music play
// more often, but not as much more.
func weigh(albums map[string][]music.Album) []radio.Artist {
	var out []radio.Artist
	for k, as := range albums {
		n := 0
		for _, al := range as {
			n += max(al.Tracks, 1)
		}
		out = append(out, radio.Artist{Key: k, Weight: math.Sqrt(float64(n))})
	}
	slices.SortFunc(out, func(x, y radio.Artist) int { return cmp.Compare(x.Key, y.Key) })
	return out
}
