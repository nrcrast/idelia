package ui

import (
	"context"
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
	part  string // named beside its first row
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
	var gs []treelist.Group
	add := func(id string, r homeRow) { gs = append(gs, treelist.Group{ID: id, Data: r}) }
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
	top := a.homeList.AtTop()
	a.homeList.SetGroups(gs)
	if top {
		a.homeList.Top()
	}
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
		body = a.homeList.View(a.theme, iw, true)
	case loading:
		body = a.middle(iw, ih, a.theme.Muted, "Loading albums…")
	case failed != nil:
		body = a.middle(iw, ih, a.theme.Error, failed.Error()+"\n\nPress r to try again.")
	default:
		body = a.middle(iw, ih, a.theme.Muted, "There is nothing to suggest yet. Press 2 for all albums.")
	}
	return panel.Render(a.theme, panel.Opts{Title: "Home", Counter: counter, Focused: true, Width: w, Height: h}, body)
}

// partColumn is the name of a part of a list beside its first row, with what is
// left of the width.
func partColumn(name string, w int) (string, int) {
	n := 17
	if w < 80 {
		n = 10
		switch name {
		case "Recently changed":
			name = "Changed"
		case partSimilar:
			name = "Similar"
		case partLiked:
			name = "Releases"
		case partArtists:
			name = "Artists"
		}
	}
	if w < 60 {
		return "", w
	}
	return " " + col(name, n), w - n - 1
}

func (a *App) homeRow(r treelist.Row, w int) string {
	x := r.Data.(homeRow)
	part := ""
	if rows := a.homeList.Rows(); r.Group == 0 || rows[r.Group-1].Data.(homeRow).part != x.part {
		part = x.part
	}
	part, w = partColumn(part, w)
	note := min(36, w*2/5)
	rest := max(w-1-2-2-note-1, 2)
	switch {
	case x.fresh != nil:
		return part + newColumns(*x.fresh, w)
	case x.isNew:
		return part + " " + col("+ New station", rest+2) + "  " + col(x.note, note) + " "
	case x.station.Is():
		return part + " " + col(x.station.Name(), rest+2) + "  " + col(x.note, note) + " "
	}
	artist := rest * 2 / 5
	return part + " " + col(x.album.Artist, artist) + "  " + a.withPlace(x.album.Title, librariesOf(x.album), rest-artist) + "  " + col(x.note, note) + " "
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
