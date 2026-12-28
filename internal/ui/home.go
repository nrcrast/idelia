package ui

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

const (
	rediscover = 6  // albums to rediscover on Home
	changed    = 20 // and that changed lately
	// homeWait is how long Home waits for all libraries before it shows what
	// is there.
	homeWait = 3 * time.Second
)

// homeMsg says that homeWait is over.
type homeMsg struct{ gen int }

// picks are the albums on Home.
type picks struct {
	made                bool
	rediscover, changed []music.Album
}

// homeRow is a line on Home.
type homeRow struct {
	part  string // the heading it is under
	more  string // for a row that shows the rest of this part
	album music.Album
	note  string // why it is here
	goOn  bool   // it is where the music stopped

	station music.Station // instead of an album
	isNew   bool          // it makes a station
	fresh   *newRow       // new music
}

// pick chooses the albums on Home, once they are loaded. Until then, what is
// there stays.
func (a *App) pick() {
	loading := slices.ContainsFunc(a.view(), func(sh *shelf) bool { return sh.loading })
	if loading && (a.picks.made || !a.homeLate) {
		return
	}
	now := time.Now()
	libs := a.libraries()
	a.picks = picks{made: !loading}
	a.picks.rediscover = music.Rediscover(a.albums, rediscover, now, func(al music.Album) bool {
		return slices.ContainsFunc(al.Copies, func(c music.Copy) bool { return libs[c.Library] != nil && !libs[c.Library].Local() })
	})
	for _, al := range music.Sort(a.albums, music.ByChanged) {
		if al.Added.IsZero() && al.Changed.IsZero() || len(a.picks.changed) == changed {
			break
		}
		a.picks.changed = append(a.picks.changed, al)
	}
}

// showHome lists what is on Home.
func (a *App) showHome() {
	type part struct {
		name string
		rows []treelist.Group
	}
	var parts []part
	add := func(id string, r homeRow) {
		if len(parts) == 0 || parts[len(parts)-1].name != r.part {
			parts = append(parts, part{name: r.part})
		}
		p := &parts[len(parts)-1]
		p.rows = append(p.rows, treelist.Group{ID: id, Data: r, Heading: r.part})
	}
	now := time.Now()
	if s := a.player.State(); s.Count > 0 && !s.Playing && !s.Over {
		add("continue", homeRow{part: "Continue", album: a.albumOf(s.Track), note: s.Track.Title + ", at " + clock(s.Position), goOn: true})
	}
	for _, r := range a.homeNews() {
		add("new "+r.fresh.id, r)
	}
	for _, al := range a.picks.rediscover {
		add("rediscover "+al.ID, homeRow{part: "Rediscover", album: al, note: rediscoverNote(al, now)})
	}
	for _, r := range a.stationRows() {
		add("station "+r.station.Name(), r)
	}
	for _, al := range a.picks.changed {
		add("changed "+al.ID, homeRow{part: "Recently changed", album: al, note: changedNote(al, now)})
	}
	var counts []int
	var whole []bool
	for _, p := range parts {
		counts = append(counts, len(p.rows))
		whole = append(whole, a.homeAll[p.name] || p.name == "Stations")
	}
	h, _, _ := a.layout()
	var gs []treelist.Group
	for i, n := range share(counts, whole, h-2) {
		p := parts[i]
		gs = append(gs, p.rows[:n]...)
		if left := len(p.rows) - n; left > 0 {
			gs = append(gs, treelist.Group{ID: "more " + p.name, Heading: p.name, Data: homeRow{part: p.name, more: p.name, note: fmt.Sprintf("… %d more", left)}})
		}
	}
	top := a.homeList.AtTop()
	a.homeList.SetGroups(headOnce(gs))
	if top {
		a.homeList.Top()
	}
}

// moreRows is under the cursor on a row that shows the rest of a part.
type moreRows struct{}

// showMore shows all of a part of Home, with the cursor on the first row that
// was hidden.
func (a *App) showMore(part string) {
	var before string
	if at := a.homeList.Cursor(); at > 0 {
		before = a.homeList.Rows()[at-1].ID
	}
	if a.homeAll == nil {
		a.homeAll = map[string]bool{}
	}
	a.homeAll[part] = true
	a.showHome()
	if a.homeList.Select(before) {
		a.homeList.Down()
	}
}

// share says how many rows of each part are shown in a number of lines: at
// least two, and as even as they allow. Each part also needs a line for its
// heading, an empty one, and one that tells of the rest.
func share(counts []int, whole []bool, lines int) []int {
	out := make([]int, len(counts))
	used := -1 // the first has no empty line
	need := func(i, n int) int {
		if n < counts[i] {
			return 2 + n + 1
		}
		return 2 + n
	}
	for i, c := range counts {
		out[i] = min(c, 2)
		if whole[i] || c == 3 { // a line that says "1 more" needs as much room
			out[i] = c
		}
		used += need(i, out[i])
	}
	for grown := true; grown; {
		grown = false
		for i, c := range counts {
			if out[i] == c {
				continue
			}
			n := out[i] + 1
			if n == c-1 {
				n = c
			}
			if more := need(i, n) - need(i, out[i]); used+more <= lines {
				used += more
				out[i] = n
				grown = true
			}
		}
	}
	return out
}

// albumOf returns the album of a track, or only its names if it isn't in the
// libraries shown.
func (a *App) albumOf(t music.Track) music.Album {
	i := slices.IndexFunc(a.albums, func(al music.Album) bool {
		return slices.Contains(al.Copies, music.Copy{Library: t.Library, ID: t.AlbumID})
	})
	if i < 0 {
		return music.Album{Title: t.Album, Artist: t.Artist}
	}
	return a.albums[i]
}

func rediscoverNote(al music.Album, now time.Time) string {
	if al.Plays > 0 {
		return "last played in " + month(al.Played, now)
	}
	if al.Added.IsZero() {
		return "never played"
	}
	since := al.Added.Local().Format("January")
	if al.Added.Local().Year() != now.Year() {
		since = al.Added.Local().Format("2006")
	}
	return "never played, yours since " + since
}

func changedNote(al music.Album, now time.Time) string {
	if al.Changed.Sub(al.Added) > 24*time.Hour {
		return "changed " + day(al.Changed, now)
	}
	return "added " + day(al.Added, now)
}

func month(t, now time.Time) string {
	t = t.Local()
	if t.Year() == now.Year() {
		return t.Format("January")
	}
	return t.Format("January 2006")
}

func day(t, now time.Time) string {
	t = t.Local()
	switch t.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return "today"
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return "yesterday"
	}
	if t.Year() == now.Year() {
		return t.Format("2 January")
	}
	return t.Format("2 January 2006")
}

func (a *App) homeView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	loading := false
	var failed error
	for _, sh := range a.view() {
		loading = loading || sh.loading
		if sh.err != nil && failed == nil {
			failed = sh.err
		}
	}
	counter := ""
	if loading {
		counter = "loading…"
	} else if a.homeList.Len() > 0 {
		counter = a.gone()
	}
	var body string
	switch {
	case a.homeList.Len() > 0:
		a.homeList.SetHeight(max(ih, 1))
		body = a.homeList.View(a.theme, iw, !a.covered())
	case loading:
		body = a.middle(iw, ih, a.theme.Muted, "Loading albums…")
	case failed != nil:
		body = a.middle(iw, ih, a.theme.Error, failed.Error()+"\n\nPress r to try again.")
	default:
		body = a.middle(iw, ih, a.theme.Muted, "There is nothing to suggest yet. Press 2 for all albums.")
	}
	return panel.Render(a.theme, panel.Opts{Title: "Home", Counter: counter, Focused: !a.covered(), Thumb: thumb(&a.homeList, 0), Width: w, Height: h}, body)
}

func (a *App) homeRow(r treelist.Row, w int) string {
	x := r.Data.(homeRow)
	switch {
	case x.fresh != nil:
		return a.newColumns(r, *x.fresh, w)
	case x.more != "":
		return " " + tint(r, a.theme.Muted, col(x.note, max(w-1, 1)))
	case x.isNew:
		return a.threeColumns(r, "+ New station", "", nil, x.note, w)
	case x.station.Is():
		return a.threeColumns(r, x.station.Name(), "", nil, x.note, w)
	}
	return a.threeColumns(r, x.album.Title, x.album.Artist, librariesOf(x.album), x.note, w)
}

// Shuffling.

// shuffled returns the tracks in any order.
func shuffled(ts []music.Track) []music.Track {
	ts = slices.Clone(ts)
	rand.Shuffle(len(ts), func(i, j int) { ts[i], ts[j] = ts[j], ts[i] })
	return ts
}

// shuffle plays what is under the cursor in any order, on Home everything, or
// mixes the rest of the queue.
func (a *App) shuffle() tea.Cmd {
	if a.tab == tabQueue {
		a.player.Shuffle()
		a.showQueue()
		return a.say("The rest of the queue is shuffled", false)
	}
	if a.tab == tabHome {
		return a.shuffleAll()
	}
	if a.onAlbums() {
		return a.withAlbum(shuffleIt)
	}
	if a.tab == tabPlaylists && a.pl.open != "" {
		return a.usePlaylist(a.pl.open, shuffleIt)
	}
	switch x := a.under().(type) {
	case music.Playlist:
		return a.usePlaylist(playlistKey(x), shuffleIt)
	case music.Album:
		return a.fetch(x, shuffleIt)
	case music.Artist:
		return a.shuffleArtist(x)
	}
	return a.say("Only albums, artists and playlists can be shuffled", false)
}

// shuffleArtist plays all of an artist's albums in any order.
func (a *App) shuffleArtist(ar music.Artist) tea.Cmd {
	var as []music.Album
	for _, al := range a.albums {
		if music.ArtistID(al.Artist) == ar.ID {
			as = append(as, al)
		}
	}
	seq, libs, prefer := a.newWish(), a.libraries(), a.prefer()
	return tea.Batch(a.say("Reading "+plural(len(as), "album")+"…", false), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var mu sync.Mutex
		m := trackAlbumMsg{seq: seq}
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4) // so many at once
		for _, al := range as {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				ts, _, err := music.Pick(ctx, libs, al.Copies, prefer)
				mu.Lock()
				defer mu.Unlock()
				m.tracks = append(m.tracks, ts...)
				if err != nil {
					m.err = err
				}
			})
		}
		wg.Wait()
		m.tracks = shuffled(m.tracks)
		return m
	})
}

// repeat goes to the next way to repeat.
func (a *App) repeat() tea.Cmd {
	return a.say(map[player.Repeat]string{
		player.RepeatOff: "Nothing is repeated",
		player.RepeatAll: "The whole queue is repeated",
		player.RepeatOne: "This track is repeated",
	}[a.player.ChangeRepeat()], false)
}

func repeatName(r player.Repeat) string {
	switch r {
	case player.RepeatAll:
		return " · repeat all"
	case player.RepeatOne:
		return " · repeat track"
	}
	return ""
}
