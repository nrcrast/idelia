// Package ui is idelia's terminal interface.
package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui/actionbar"
	"github.com/nrcrast/idelia/internal/ui/overlay"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/theme"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

const (
	// bothPanes is the narrowest screen that shows albums and tracks side
	// by side.
	bothPanes = 100
	// narrow screens leave out what matters least.
	narrow = 80
	// nowH is the height of the now-playing panel.
	nowH = 4
	// settle is how long the cursor rests on an album before its tracks are
	// loaded.
	settle = 150 * time.Millisecond

	noticeTime = 8 * time.Second
	// keepAfter is how long after a change the queue is saved.
	keepAfter = time.Second
	// keepEvery is how often it is saved while a track plays.
	keepEvery = 30 * time.Second

	seekStep   = 10 * time.Second
	volumeStep = 5
)

// Player is what plays (see player.Player).
type Player interface {
	Play(queue []music.Track, start int) error
	Jump(i int) error
	Add(ts []music.Track, next bool)
	Move(i, by int) int
	Remove(i int)
	Clear()
	TogglePause() error
	Next()
	Previous()
	Seek(by time.Duration)
	SeekTo(at time.Duration)
	ChangeVolume(by int)
	Shuffle()
	PlayMix(ts []music.Track, m player.Mix) error
	Follow(m player.Mix)
	Extend(ts []music.Track)
	SetGain(g player.Gain)
	ChangeRepeat() player.Repeat
	State() player.State
	Queue() []music.Track
	Changed() <-chan struct{}
}

// Options configures the interface.
type Options struct {
	Config config.Config
	Sharing
	// Share returns what to use for another config, and Pair gets access to a
	// server; both nil if that isn't possible here.
	Share  func(config.Config) (Sharing, error)
	Pair   func(ctx context.Context, address, code string) (config.Server, error)
	Open   func(config.Library) (music.Library, error)
	Player Player
	// Keep saves the queue.
	Keep func() error
	// Similar returns the names of artists similar to one, by its MusicBrainz
	// ID, from a service outside. It may be nil.
	Similar func(ctx context.Context, mbid string) ([]string, error)
	// OpenLink shows a page in the browser.
	OpenLink func(string) error
	// Cover reads the picture of a track's album.
	Cover func(context.Context, music.Track) (image.Image, error)
	// Lyrics reads the words of a track; nil if there are none.
	Lyrics func(context.Context, music.Track) (*lyrics.Lyrics, error)
	// CoversHere is the way to draw them in this terminal whatever the
	// settings say, and CoversBest the best one it supports.
	CoversHere, CoversBest cover.Way
	// Shower shows the pictures; default cover.Kitty.
	Shower cover.Shower
	// Terminal gets the pictures.
	Terminal io.Writer
	// CheckEvery is how often servers are asked for changes; default a minute.
	CheckEvery time.Duration
	// Plex lets this device into a Plex account; nil if Plex can't be used here.
	Plex func() PlexSignIn
	// OnlyServers leaves out folders, where there are none, as in a page.
	OnlyServers bool
	// Page is set in a browser.
	Page *Page
	// Reach says what to expect when a server's address is used, and whether
	// it can't work. It may be nil.
	Reach func(address string) (note string, blocked bool)
	// Look is what the colours depend on.
	Look theme.Terminal
	// Static stops cursors blinking, for tests.
	Static bool
	// Now is the time for what depends on the day; default time.Now.
	Now func() time.Time
}

type pane int

const (
	paneAlbums pane = iota
	paneTracks
)

type (
	albumsMsg struct {
		shelf  *shelf
		gen    int
		albums []music.Album
		next   <-chan albumsMsg // nil after the last one
		err    error
	}
	settledMsg struct{ seq int }
	tracksMsg  struct {
		gen    int
		key    string
		copy   int
		tracks []music.Track
		err    error
	}
	playerMsg       struct{}
	noticeTimeupMsg struct{ id int }
	keepMsg         struct{ edit int }
	keptMsg         struct{ err error }
)

// shelf is one library and what is known of it.
type shelf struct {
	cfg     config.Library
	lib     music.Library
	albums  []music.Album
	loading bool
	err     error
	gen     int // changes when it is loaded again
	// scanning: the server looks for new files.
	scanning bool
	checking bool   // it is asked whether it did
	scan     string // its last one that is known
	// before has the IDs of the albums that were known, to tell what is new.
	before map[string]bool
	ctx    context.Context
	cancel context.CancelFunc
}

func (s *shelf) name() string { return s.cfg.Name }

// tracklist is the tracks of the copy of an album that is used.
type tracklist struct {
	copy   int
	tracks []music.Track
}

// use says what to do with tracks once they are here.
type use int

const (
	playIt use = iota
	addLast
	addNext
	shuffleIt
)

// plays reports whether it starts music.
func (u use) plays() bool { return u == playIt || u == shuffleIt }

// App is the program's model.
type App struct {
	o     Options
	theme theme.Theme
	setup *setup // nil once there is a library
	w, h  int

	shelves  []*shelf
	player   Player
	settings *settings // nil when not shown

	help   bool
	helpAt int

	tab         tab
	albums      []music.Album               // of the view, by artist, before the filter
	twins       map[music.Copy][]music.Copy // servers' copies of local albums
	artistCount int                         // before the filter
	artist      music.Artist                // whose albums are shown; without an ID if none
	tabWas      tab                         // before the search
	usual       string                      // where nearly all albums are, see place
	albumWas    string                      // under the cursor when the albums were left
	filter      textinput.Model
	query       textinput.Model
	typing      bool // the filter or, on the search screen, the query has focus
	search      search
	edit        int           // the player's last
	keptAt      time.Duration // in keepEvery
	wish        int           // changes with each thing the user wants to hear
	begun       int           // the last wish that plays

	cover covers
	peek  struct { // the albums of the artist under the cursor
		of     string
		albums []music.Album
	}
	words        words
	queueParts   [2]int // from where to where the queue was added by hand
	usualInQueue string

	pl       playlists
	plList   treelist.Model
	plTracks treelist.Model
	marks    marks
	menu     *menu   // nil when not shown
	picker   *picker // nil when not shown
	prompt   *prompt // the same
	quitting bool    // once playlists are saved

	picks        picks
	homeAll      map[string]bool // parts of Home that are shown whole
	station      station         // that plays
	disc         discovery
	looked       looked
	syncing      syncing
	handing      handing
	apart        map[music.Copy]music.Album // of libraries kept apart
	newList      treelist.Model
	dropping     music.Station       // to remove when x is pressed again
	genres       map[string][]string // of the albums shown; nil until needed
	stationNotes map[music.Station]string
	lastMenu     *menu // the one before a choice from it
	mixing       bool  // more tracks for a mix are on their way
	mixAt        int   // the place in the queue where they were last asked for
	homeLate     bool  // Home has waited long enough
	pane         pane
	homeList     treelist.Model
	artistList   treelist.Model
	foundList    treelist.Model
	queueList    treelist.Model
	albumList    treelist.Model
	trackList    treelist.Model
	shown        music.Album // whose tracks are listed; without an ID if none
	settleSeq    int
	gen          int                  // changes when the tracks are forgotten
	tracks       map[string]tracklist // by trackKey
	asked        map[string]bool      // on their way, by trackKey
	forced       map[string]int       // copies the user picked, by album ID
	trackErr     error
	when         map[string][]use // what to do with tracks on their way, by trackKey

	notice   string
	isErr    bool
	begunID  int // the message that news may replace
	noticeID int
	seenID   int // the player's last notice
}

// New returns the program's model.
func New(o Options) (*App, error) {
	th, _ := theme.Get(o.Config.Theme, o.Look)
	a := &App{mixAt: -1, pl: newPlaylists(), o: o, theme: th, player: o.Player, forced: map[string]int{}}
	a.forgetTracks()
	for _, in := range []*textinput.Model{&a.filter, &a.query} {
		*in = newField(100, 0, o.Static)
	}
	a.albumList, a.trackList = treelist.New(a.albumRow), treelist.New(a.trackRow)
	a.artistList, a.foundList, a.queueList = treelist.New(a.artistRow), treelist.New(a.foundRow), treelist.New(a.queueRow)
	a.homeList, a.plList, a.plTracks = treelist.New(a.homeRow), treelist.New(a.playlistRow), treelist.New(a.playlistTrackRow)
	a.newList = treelist.New(a.newRowView)
	a.disc.owned = suggest.NewOwned(nil)
	a.newList.Stay, a.homeList.Stay = true, true
	a.newList.Airy, a.homeList.Airy, a.foundList.Airy, a.queueList.Airy = true, true, true, true
	for _, l := range []*treelist.Model{&a.newList, &a.albumList, &a.trackList, &a.artistList, &a.foundList, &a.queueList, &a.homeList, &a.plList, &a.plTracks} {
		l.Flat = true
		l.IsChosen = func(r treelist.Row) bool { return len(a.marks.items) > 0 && a.marks.has(dataOf(r)) }
	}
	a.edit = o.Player.State().Edit
	o.Player.SetGain(a.gain())
	for _, l := range o.Config.Libraries {
		if err := a.open(l); err != nil {
			return nil, err
		}
	}
	if len(a.shelves) == 0 {
		a.setup = newSetup(th, true, o)
	}
	return a, nil
}

func (a *App) open(l config.Library) error {
	lib, err := a.o.Open(l)
	if err != nil {
		return fmt.Errorf("library %q: %w", l.Name, err)
	}
	a.shelves = append(a.shelves, &shelf{cfg: l, lib: lib, cancel: func() {}})
	return nil
}

// Init starts loading.
func (a *App) Init() tea.Cmd {
	return tea.Batch(a.reload(), a.check(), a.waitPlayer(), a.checkLater(), a.syncNow(false), textinput.Blink)
}

func (a *App) waitPlayer() tea.Cmd {
	ch := a.player.Changed()
	return func() tea.Msg { <-ch; return playerMsg{} }
}

// reload reads all libraries again. What is known stays until then.
func (a *App) reload() tea.Cmd {
	a.forgetTracks()
	var cmds []tea.Cmd
	for _, sh := range a.shelves {
		cmds = append(cmds, a.load(sh))
	}
	a.homeLate = false
	gen := a.gen
	cmds = append(cmds, tea.Tick(homeWait, func(time.Time) tea.Msg { return homeMsg{gen} }))
	a.arrange()
	return tea.Batch(append(cmds, a.moved())...)
}

func (a *App) load(sh *shelf) tea.Cmd {
	sh.cancel()
	sh.ctx, sh.cancel = context.WithCancel(context.Background())
	sh.gen++
	sh.loading, sh.err = true, nil
	ch, ctx, gen, lib := make(chan albumsMsg), sh.ctx, sh.gen, sh.lib
	go func() {
		send := func(m albumsMsg) {
			m.shelf, m.gen = sh, gen
			select {
			case ch <- m:
			case <-ctx.Done():
			}
		}
		var last []music.Album
		err := lib.Albums(ctx, func(as []music.Album) { last = as; send(albumsMsg{albums: as, next: ch}) })
		send(albumsMsg{albums: last, err: err})
	}()
	return nextAlbums(ctx, ch)
}

func nextAlbums(ctx context.Context, ch <-chan albumsMsg) tea.Cmd {
	return func() tea.Msg {
		select {
		case m := <-ch:
			return m
		case <-ctx.Done():
			return nil
		}
	}
}

// Update handles a message.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := a.update(msg)
	return m, tea.Batch(cmd, a.tendCover(), a.tendLyrics())
}

func (a *App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		a.showHome() // as many rows as fit
		return a, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return a, a.quit()
		}
		if a.setup != nil {
			done, cmd := a.setup.key(msg)
			if done == setupLeft {
				if a.setup.first {
					return a, a.leave()
				}
				a.setup = nil
			}
			return a, cmd
		}
		return a, a.key(msg)
	case plexMsg:
		if a.setup == nil {
			return a, nil
		}
		lib, cmd := a.setup.plexAnswer(msg)
		if lib != nil && a.setup.only {
			a.setup = nil
			return a, tea.Batch(a.say("The idelia server uses "+lib.Name, false), a.syncLater())
		}
		if lib != nil {
			return a, a.finishSetup(*lib)
		}
		return a, cmd
	case checkedMsg:
		if a.setup == nil || !a.setup.checked(msg) {
			return a, nil
		}
		if a.setup.page {
			if err := a.o.Page.Stay(a.setup.stay); err != nil {
				a.setup.say(err.Error(), true)
				return a, nil
			}
		}
		if msg.server != (config.Server{}) {
			return a, a.paired(pairedMsg{server: msg.server, libs: msg.libs})
		}
		return a, a.finishSetup(msg.lib)
	}
	switch msg := msg.(type) {
	case wordsMsg, wordsTickMsg:
		a.wordsMessage(msg)
		return a, nil
	case coverMsg, coverDueMsg, coverSentMsg:
		return a, a.coverMessage(msg)
	case albumsMsg:
		if msg.gen != msg.shelf.gen {
			return a, nil
		}
		return a, a.gotAlbums(msg)
	case settledMsg:
		if msg.seq == a.settleSeq {
			return a, a.fetchTracks()
		}
	case tracksMsg:
		if msg.gen == a.gen {
			return a, a.gotTracks(msg)
		}
	case searchMsg:
		if msg.seq == a.search.seq {
			return a, a.find()
		}
	case foundMsg:
		a.gotFound(msg)
	case trackAlbumMsg:
		if msg.seq == a.wish {
			cmd := tea.Cmd(nil)
			if len(msg.tracks) > 0 || msg.err == nil {
				cmd = a.play(msg.tracks, msg.at)
			}
			if msg.err != nil {
				cmd = tea.Batch(cmd, a.say("Not everything can be read: "+msg.err.Error(), true))
			}
			return a, cmd
		}
	case listsMsg:
		return a, a.gotLists(msg)
	case linkMsg:
		return a, a.opened(msg)
	case radioMsg:
		return a, a.gotRadio(msg)
	case mixMsg:
		return a, a.gotMix(msg)
	case checkMsg:
		return a, tea.Batch(a.check(), a.checkLater(), a.discoverLater(), a.handAgain(), a.syncDue())
	case lookedMsg:
		return a, a.gotLook(msg)
	case syncMsg:
		if msg.seq != a.syncing.seq {
			return a, nil
		}
		return a, a.syncNow(false)
	case pairedMsg:
		return a, a.paired(msg)
	case serverMsg:
		return a, a.gotServer(msg)
	case toldMsg:
		return a, a.told(msg)
	case newsMsg:
		return a, a.tellNews(msg.text)
	case leftMsg:
		return a, a.say(msg.done+", but the idelia server doesn't know. Take this device's access away on another one", true)
	case codeMsg:
		return a, a.gotCode(msg)
	case syncedMsg:
		return a, a.synced(msg)
	case handMsg:
		return a, a.hand(msg)
	case handedMsg:
		return a, a.handed(msg)
	case checkedScanMsg:
		return a, a.checked(msg)
	case scannedMsg:
		return a, a.scanned(msg)
	case marksMsg:
		return a, a.gotMarks(msg)
	case playlistsMsg:
		return a, a.gotPlaylists(msg)
	case playlistMsg:
		return a, a.gotPlaylist(msg)
	case savePlaylistMsg:
		if e := a.pl.edits[msg.key]; e != nil && e.seq == msg.seq {
			return a, a.savePlaylist(msg.key)
		}
	case savedPlaylistMsg:
		return a, a.savedPlaylist(msg)
	case playlistDoneMsg:
		return a, a.playlistDone(msg)
	case quitMsg:
		return a, a.leave()
	case homeMsg:
		if msg.gen == a.gen {
			a.homeLate = true
			a.pick()
			a.showHome()
		}
	case playerMsg:
		cmds := []tea.Cmd{a.waitPlayer()}
		s := a.player.State()
		if s.NoticeID != a.seenID {
			a.seenID = s.NoticeID
			cmds = append(cmds, a.say(s.Notice, true))
		}
		if s.Edit != a.edit {
			a.edit = s.Edit
			a.showQueue()
			a.showHome()
			cmds = append(cmds, tea.Tick(keepAfter, func(time.Time) tea.Msg { return keepMsg{s.Edit} }))
		}
		if cmd := a.moreMix(s); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if at := s.Position / keepEvery; s.Playing && at != a.keptAt { // the place in the track
			a.keptAt = at
			cmds = append(cmds, func() tea.Msg { return keptMsg{a.o.Keep()} })
		}
		return a, tea.Batch(cmds...)
	case keepMsg:
		if msg.edit == a.edit { // nothing changed since
			return a, func() tea.Msg { return keptMsg{a.o.Keep()} }
		}
	case keptMsg:
		if msg.err != nil {
			return a, a.say("The queue can't be saved: "+msg.err.Error(), true)
		}
	case noticeTimeupMsg:
		if msg.id == a.noticeID {
			a.notice = ""
		}
	case tea.PasteMsg:
		switch {
		case a.setup != nil:
			return a, a.setup.input(msg)
		case a.prompt != nil:
			var cmd tea.Cmd
			a.prompt.in, cmd = a.prompt.in.Update(msg)
			return a, cmd
		case a.typing && !a.covered():
			return a, a.edited(msg)
		}
	case tea.MouseMsg:
		if a.setup == nil && a.menu == nil && a.picker == nil && a.prompt == nil {
			return a, a.mouse(msg)
		}
	default:
		if a.setup != nil {
			return a, a.setup.input(msg)
		}
		if a.prompt != nil {
			var cmd tea.Cmd
			a.prompt.in, cmd = a.prompt.in.Update(msg)
			return a, cmd
		}
		if a.typing {
			var cmd tea.Cmd
			in := a.input()
			*in, cmd = in.Update(msg)
			return a, cmd
		}
	}
	return a, nil
}

func (a *App) finishSetup(l config.Library) tea.Cmd {
	c := a.o.Config
	if i := slices.IndexFunc(c.Libraries, func(x config.Library) bool { return a.through(l) && x.URL == l.URL && x.User == l.User }); i >= 0 {
		// The idelia server has signed in to it again.
		a.setup, a.settings = nil, nil
		return tea.Batch(a.say("The idelia server uses "+l.User, false), a.load(a.shelves[i]))
	}
	l.Name = c.FreeName(l.Name)
	c.Libraries = append(slices.Clone(c.Libraries), l)
	c.View = "" // show it with the others
	if err := a.o.Save(c); err != nil {
		a.setup.say("That works, but the settings can't be saved: "+err.Error(), true)
		return nil
	}
	a.o.Config = c
	if err := a.open(l); err != nil {
		a.setup.say(err.Error(), true)
		return nil
	}
	a.setup, a.settings = nil, nil
	cmd := a.load(a.shelves[len(a.shelves)-1])
	a.arrange()
	return tea.Batch(cmd, a.moved())
}

// newsMsg tells something that nobody waits for.
type newsMsg struct{ text string }

// begin says what begins, until there is news of it.
func (a *App) begin(text string) tea.Cmd {
	cmd := a.say(text, false)
	a.begunID = a.noticeID
	return cmd
}

// tellNews says something once no other message is there, such as a question
// that the user has just been asked.
func (a *App) tellNews(text string) tea.Cmd {
	if a.notice != "" && a.noticeID != a.begunID {
		return tea.Tick(time.Second, func(time.Time) tea.Msg { return newsMsg{text} })
	}
	return a.say(text, false)
}

// now is the time for what depends on the day.
func (a *App) now() time.Time {
	if a.o.Now != nil {
		return a.o.Now()
	}
	return time.Now()
}

func (a *App) say(text string, isErr bool) tea.Cmd {
	a.notice, a.isErr = text, isErr
	a.noticeID++
	id := a.noticeID
	return tea.Tick(noticeTime, func(time.Time) tea.Msg { return noticeTimeupMsg{id} })
}

func (a *App) gotAlbums(m albumsMsg) tea.Cmd {
	sh := m.shelf
	// While loading again, the old list is better than a part of the new.
	if m.err == nil && (m.next == nil || len(m.albums) > len(sh.albums)) {
		sh.albums = m.albums
	}
	var cmd tea.Cmd
	if m.next == nil {
		sh.loading, sh.err = false, m.err
		if m.err != nil {
			cmd = a.say(sh.name()+": "+m.err.Error(), true)
			sh.albums, sh.before = nil, nil // they can't be played
		} else {
			cmd = a.news(sh)
		}
	} else {
		cmd = nextAlbums(sh.ctx, m.next)
	}
	top := a.albumList.AtTop()
	a.arrange()
	if top {
		a.albumList.Top()
	}
	return tea.Batch(cmd, a.moved(), a.settled())
}

// view returns the shelves shown: one, or those that are mixed.
func (a *App) view() []*shelf {
	for _, sh := range a.shelves {
		if sh.name() == a.o.Config.View {
			return []*shelf{sh}
		}
	}
	return a.mixed()
}

// changeView shows the next library, or all of them.
func (a *App) changeView(by int) tea.Cmd {
	names := a.views()
	at := max(slices.Index(names, a.o.Config.View), 0)
	c := a.o.Config
	c.View = names[(at+by+len(names))%len(names)]
	_, cmd := a.save(c)
	a.o.Config = c // even if it won't be remembered
	a.pane, a.artist, a.picks = paneAlbums, music.Artist{}, picks{}
	a.arrange()
	if a.search.text != "" {
		cmd = tea.Batch(cmd, a.find())
	}
	if a.tab == tabPlaylists {
		cmd = tea.Batch(cmd, a.loadPlaylists(a.viewNames()...))
	}
	return tea.Batch(cmd, a.moved())
}

// arrange makes the lists of the view.
func (a *App) arrange() {
	var lists []music.List
	for _, sh := range a.view() {
		lists = append(lists, music.List{Library: sh.name(), Albums: sh.albums})
	}
	a.albums = music.Merge(lists...)
	a.genres, a.stationNotes = nil, nil
	in := make([]string, len(a.albums))
	for i, al := range a.albums {
		in[i] = place(librariesOf(al))
	}
	a.usual = usual(in)
	a.pick()
	a.showHome()
	all := a.albums
	if len(lists) < len(a.shelves) {
		lists = nil
		for _, sh := range a.shelves {
			lists = append(lists, music.List{Library: sh.name(), Albums: sh.albums})
		}
		all = music.Merge(lists...)
	}
	a.twins = music.Twins(all, a.libraries())
	var own []music.Album
	for _, sh := range a.mixed() {
		own = append(own, sh.albums...)
	}
	a.disc.owned = suggest.NewOwned(own)
	a.noteApart()
	a.showNew()
	a.refilter()
	a.showFound()
}

func (a *App) libraries() map[string]music.Library {
	libs := map[string]music.Library{}
	for _, sh := range a.shelves {
		libs[sh.name()] = sh.lib
	}
	return libs
}

// withTwins notes where else the plays of the tracks count.
func (a *App) withTwins(ts []music.Track) []music.Track {
	ts = slices.Clone(ts)
	for i, t := range ts {
		ts[i].Twins = a.twins[music.Copy{Library: t.Library, ID: t.AlbumID}]
	}
	return ts
}

// refilter lists the artists and albums that match the filter: each of its
// words is in the name, or in the artist or the title.
func (a *App) refilter() {
	if a.tab == tabPlaylists {
		a.showPlaylists()
		return
	}
	words := strings.Fields(music.Fold(a.filter.Value()))
	var gs []treelist.Group
	if a.tab == tabArtists && a.artist.ID == "" {
		all := music.Artists(a.albums)
		a.peek.of = "" // its albums may have changed
		a.artistCount = len(all)
		for _, ar := range all {
			if music.Matches(words, ar.Name) {
				gs = append(gs, treelist.Group{ID: ar.ID, Data: ar})
			}
		}
		a.artistList.SetGroups(gs)
		return
	}
	list := a.albums // an artist's are by year
	if a.artist.ID == "" {
		list = music.Sort(list, music.Order(a.o.Config.Order))
	}
	for _, al := range list {
		if a.artist.ID != "" && music.ArtistID(al.Artist) != a.artist.ID {
			continue
		}
		if music.Matches(words, al.Artist, al.Title) {
			gs = append(gs, treelist.Group{ID: al.ID, Data: al})
		}
	}
	a.albumList.SetGroups(gs)
}

func (a *App) album() (music.Album, bool) {
	r, ok := a.albumList.Current()
	if !ok {
		return music.Album{}, false
	}
	return r.Data.(music.Album), true
}

// trackKey stands for the tracks of an album: which copies it has, and which
// of them the user picked.
func (a *App) trackKey(al music.Album) string {
	k := fmt.Sprintf("%q", al.Copies)
	if i, ok := a.forced[al.ID]; ok && i < len(al.Copies) {
		k += fmt.Sprint(i)
	}
	return k
}

func (a *App) forgetTracks() {
	a.gen++
	a.tracks, a.asked, a.when, a.trackErr = map[string]tracklist{}, map[string]bool{}, map[string][]use{}, nil
	a.settleSeq++
	a.shown = music.Album{}
}

// moved is called when the cursor may be on another album: it shows that
// album's tracks, loading them once the cursor rests.
func (a *App) moved() tea.Cmd {
	if !a.onAlbums() {
		return nil
	}
	al, ok := a.album()
	if ok && a.shown.ID == al.ID && a.trackKey(al) == a.trackKey(a.shown) {
		return nil
	}
	if a.shown.ID != al.ID {
		a.trackList.Top()
	}
	a.shown, a.trackErr = al, nil
	a.listTracks()
	if !ok {
		a.pane = paneAlbums
		return nil
	}
	if _, ok := a.tracks[a.trackKey(al)]; ok {
		return nil
	}
	a.settleSeq++
	seq := a.settleSeq
	return tea.Tick(settle, func(time.Time) tea.Msg { return settledMsg{seq} })
}

func (a *App) listTracks() {
	ts := a.tracks[a.trackKey(a.shown)].tracks
	gs := make([]treelist.Group, len(ts))
	for i, t := range ts {
		gs[i] = treelist.Group{ID: t.ID, Data: t, Heading: heading(ts, i)}
	}
	a.trackList.SetGroups(gs)
}

// heading names the disc that starts with an album's track i, if the album has
// several.
func heading(ts []music.Track, i int) string {
	disc := max(ts[i].Disc, 1)
	if !slices.ContainsFunc(ts, func(t music.Track) bool { return t.Disc > 1 }) || i > 0 && max(ts[i-1].Disc, 1) == disc {
		return ""
	}
	for _, t := range ts {
		if max(t.Disc, 1) == disc && t.DiscTitle != "" {
			return fmt.Sprintf("Disc %d · %s", disc, t.DiscTitle)
		}
	}
	return fmt.Sprintf("Disc %d", disc)
}

// fetchTracks loads the tracks of the shown album, unless they are here or
// on their way.
func (a *App) fetchTracks() tea.Cmd {
	if a.shown.ID == "" {
		return nil
	}
	a.trackErr = nil
	return a.ask(a.shown)
}

func (a *App) ask(al music.Album) tea.Cmd {
	k := a.trackKey(al)
	if _, ok := a.tracks[k]; ok || a.asked[k] {
		return nil
	}
	return a.read(al)
}

// read reads the tracks of an album, also if they are known.
func (a *App) read(al music.Album) tea.Cmd {
	k := a.trackKey(al)
	a.asked[k] = true
	libs := a.libraries()
	gen, prefer, copies, from := a.gen, a.prefer(), al.Copies, 0
	if i, ok := a.forced[al.ID]; ok && i < len(copies) {
		copies, from = copies[i:i+1], i
	}
	return func() tea.Msg {
		ts, i, err := music.Pick(context.Background(), libs, copies, prefer)
		return tracksMsg{gen, k, from + i, ts, err}
	}
}

func (a *App) gotTracks(m tracksMsg) tea.Cmd {
	delete(a.asked, m.key)
	what, wanted := a.when[m.key]
	delete(a.when, m.key)
	shown := a.shown.ID != "" && m.key == a.trackKey(a.shown)
	if m.err != nil {
		if shown {
			a.trackErr = m.err
		}
		if wanted {
			return a.say("Can't read the album: "+m.err.Error(), true)
		}
		return nil
	}
	a.tracks[m.key] = tracklist{m.copy, m.tracks}
	if shown {
		a.listTracks()
	}
	var cmds []tea.Cmd
	for _, w := range what {
		cmds = append(cmds, a.use(m.tracks, w))
	}
	return tea.Batch(cmds...)
}

// otherCopy shows the next copy of the album.
func (a *App) otherCopy() tea.Cmd {
	n := len(a.shown.Copies)
	at, ok := a.forced[a.shown.ID]
	if !ok {
		at = a.tracks[a.trackKey(a.shown)].copy
	}
	a.forced[a.shown.ID] = (at + 1) % n
	a.trackErr = nil
	a.listTracks()
	return a.fetchTracks()
}

// newWish is called when the user wants to hear something else: what was asked
// for before and is still on its way won't play any more.
func (a *App) newWish() int {
	a.wish++
	for k, uses := range a.when {
		if uses = slices.DeleteFunc(uses, func(u use) bool { return u.plays() }); len(uses) > 0 {
			a.when[k] = uses
		} else {
			delete(a.when, k)
		}
	}
	return a.wish
}

func (a *App) play(ts []music.Track, i int) tea.Cmd {
	if len(ts) == 0 {
		return a.say("There are no tracks in it", true)
	}
	a.newWish()
	a.begun = a.wish
	if err := a.player.Play(a.withTwins(ts), i); err != nil {
		return a.say(err.Error(), true)
	}
	return nil
}

// use plays tracks, or adds them to the queue.
func (a *App) use(ts []music.Track, what use) tea.Cmd {
	switch what {
	case playIt:
		return a.play(ts, 0)
	case shuffleIt:
		return a.play(shuffled(ts), 0)
	}
	if len(ts) == 0 {
		return a.say("There are no tracks in it", true)
	}
	a.player.Add(a.withTwins(ts), what == addNext)
	if what == addNext {
		return a.say(plural(len(ts), "track")+" will play next", false)
	}
	return a.say(plural(len(ts), "track")+" added to Up next", false)
}

// fetch does something with an album's tracks, once they are here.
func (a *App) fetch(al music.Album, what use) tea.Cmd {
	k := a.trackKey(al)
	if l, ok := a.tracks[k]; ok {
		return a.use(l.tracks, what)
	}
	if what.plays() {
		a.newWish()
	}
	a.when[k] = append(a.when[k], what)
	return a.ask(al)
}

func (a *App) withAlbum(what use) tea.Cmd {
	if a.shown.ID == "" {
		return nil
	}
	a.trackErr = nil
	return a.fetch(a.shown, what)
}

// enter plays what is under the cursor, or opens an artist.
func (a *App) enter() tea.Cmd {
	if a.onAlbums() {
		if a.pane == paneTracks {
			return a.play(a.tracks[a.trackKey(a.shown)].tracks, a.trackList.Cursor())
		}
		return a.withAlbum(playIt)
	}
	r, ok := a.list().Current()
	if !ok {
		return nil
	}
	switch x := r.Data.(type) {
	case homeRow:
		if x.goOn {
			return a.togglePause()
		}
	case playlistRow:
		return a.play(a.pl.tracks[a.pl.open], x.at)
	}
	if a.tab == tabQueue {
		a.begun = a.newWish()
		if err := a.player.Jump(a.queueList.Cursor()); err != nil {
			return a.say(err.Error(), true)
		}
		return nil
	}
	switch x := a.under().(type) {
	case moreRows:
		a.showMore(r.Data.(homeRow).more)
		return nil
	case newRow:
		return a.openNew(x)
	case music.Station:
		return a.playStation(x)
	case newStation:
		return a.askStation()
	case music.Artist:
		return a.openArtist(x.ID, "")
	case music.Album:
		return a.fetch(x, playIt)
	case music.Playlist:
		return a.usePlaylist(playlistKey(x), playIt)
	case music.Track:
		return a.playFound(x)
	}
	return nil
}

// right goes into what is under the cursor.
func (a *App) right() tea.Cmd {
	if a.onAlbums() {
		return a.focusTracks()
	}
	switch x := a.under().(type) {
	case music.Artist:
		return a.openArtist(x.ID, "")
	case music.Playlist:
		return a.openPlaylist(x)
	case music.Album:
		return a.openArtist(music.ArtistID(x.Artist), x.ID)
	}
	return nil
}

// back leaves the tracks, then the filter, then the artist.
func (a *App) back(esc bool) {
	switch {
	case a.pane == paneTracks:
		a.pane = paneAlbums
	case esc && a.filter.Value() != "":
		a.filter.SetValue("")
		a.refilter()
	case a.artist.ID != "":
		a.closeArtist()
	case a.tab == tabPlaylists && a.pl.open != "":
		a.closePlaylist()
	case esc && a.tab == tabSearch:
		a.changeTab(a.tabWas)
	}
}

func (a *App) focusTracks() tea.Cmd {
	if a.shown.ID == "" {
		return nil
	}
	a.pane = paneTracks
	return a.fetchTracks()
}

// input returns the field that is typed into.
func (a *App) input() *textinput.Model {
	if a.tab == tabSearch {
		return &a.query
	}
	return &a.filter
}

// type_ puts the focus into the field.
func (a *App) type_() tea.Cmd {
	if a.tab == tabHome { // it has no filter, and most often an album is wanted
		a.query.SetValue("")
		a.search = search{seq: a.search.seq + 1}
		a.showFound()
		return a.changeTab(tabSearch)
	}
	a.typing, a.pane = true, paneAlbums
	return a.input().Focus()
}

func (a *App) leaveInput() {
	a.typing = false
	a.input().Blur()
}

func (a *App) typed(msg tea.KeyPressMsg) tea.Cmd {
	in := a.input()
	switch msg.String() {
	case "esc":
		if a.tab == tabSearch && a.foundList.Len() == 0 {
			return a.changeTab(a.tabWas)
		}
		if a.tab != tabSearch {
			in.SetValue("")
			a.refilter()
		}
		a.leaveInput()
		return a.moved()
	case "enter", "down", "tab":
		a.leaveInput()
		if a.tab == tabSearch && strings.TrimSpace(in.Value()) != a.search.text {
			return a.find()
		}
		return nil
	}
	return a.edited(msg)
}

// edited gives the field that is typed into a key or pasted text.
func (a *App) edited(msg tea.Msg) tea.Cmd {
	in := a.input()
	was := in.Value()
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	if in.Value() == was {
		return cmd
	}
	if a.tab == tabSearch {
		return tea.Batch(cmd, a.queryTyped())
	}
	a.refilter()
	return tea.Batch(cmd, a.moved())
}

func (a *App) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case a.prompt != nil:
		return a.promptKey(msg)
	case a.picker != nil:
		return a.pickerKey(k)
	case a.menu != nil:
		return a.menuKey(msg)
	case a.typing:
		return a.typed(msg)
	}
	if a.help {
		switch k {
		case "up", "k":
			a.helpAt = max(a.helpAt-1, 0)
			return nil
		case "down", "j":
			a.helpAt++
			return nil
		case "esc", "?", "q":
			a.help = false
			return nil
		}
	}
	if !a.help && a.settings == nil && a.lyricsShown() && a.lyricsKey(k) {
		return nil
	}
	for _, act := range a.actions() {
		if key.Matches(msg, act.Key) {
			return act.Exec()
		}
	}
	switch k {
	case "[":
		a.player.Seek(-seekStep)
		return nil
	case "]":
		a.player.Seek(seekStep)
		return nil
	case "-":
		a.player.ChangeVolume(-volumeStep)
		return nil
	case "+", "=":
		a.player.ChangeVolume(volumeStep)
		return nil
	case "P": // on the queue, too
		if !a.help && a.settings == nil {
			return a.addToPlaylist()
		}
	case "m":
		if !a.help && a.settings == nil {
			return a.mark()
		}
	case "M":
		if !a.help && a.settings == nil {
			return a.markAll()
		}
	case "U":
		return a.unmark()
	case "f":
		return a.scan()
	case "R": // on the queue, too
		if !a.help && a.settings == nil {
			return a.radio()
		}
	case "T": // on every screen
		if !a.help && a.settings == nil {
			return a.openTabs()
		}
	case "L":
		return a.repeat()
	case "1", "2", "3", "4", "5", "6", "7":
		return a.changeTab(tab(k[0] - '1'))
	}
	if a.help {
		return nil
	}
	if a.settings != nil {
		return a.settingsKey(k)
	}
	if a.tab == tabQueue {
		if ok, cmd := a.queueKey(k); ok {
			return cmd
		}
	}
	if a.tab == tabPlaylists {
		if ok, cmd := a.playlistKeyPress(k); ok {
			return cmd
		}
	}
	if a.tab == tabHome || a.tab == tabSuggestions {
		if ok, cmd := a.newKey(k); ok {
			return cmd
		}
	}
	if a.tab == tabHome {
		if k != "x" {
			a.dropping = music.Station{}
		}
		switch k {
		case "x":
			return a.removeStation()
		case "N":
			return a.askStation()
		}
	}
	list := a.focused()
	switch k {
	case "tab":
		switch {
		case a.tab == tabSearch:
			return a.type_()
		case a.tab == tabQueue:
			if a.playArea().on {
				a.toggleLyrics()
			}
		case a.pane == paneTracks:
			a.back(false)
		case a.onAlbums():
			return a.focusTracks()
		}
	case "enter":
		return a.enter()
	case "right", "l":
		return a.right()
	case "left", "h":
		a.back(false)
	case "esc":
		a.back(true)
	case "r":
		if a.tab == tabPlaylists {
			return tea.Batch(a.reload(), a.loadPlaylists(a.viewNames()...))
		}
		return a.reload()
	case "up", "k":
		list.Up()
	case "down", "j":
		list.Down()
	case "pgup":
		list.PageUp()
	case "pgdown":
		list.PageDown()
	case "home", "g":
		list.Top()
	case "end", "G":
		list.Bottom()
	}
	return a.moved()
}

func (a *App) togglePause() tea.Cmd {
	if !a.player.State().Playing {
		a.begun = a.newWish()
	}
	if err := a.player.TogglePause(); err != nil {
		return a.say(err.Error(), true)
	}
	return nil
}

// actions returns the keys shown at the bottom, the most useful ones first.
func (a *App) actions() []actionbar.Action {
	act := func(k, label string, run func() tea.Cmd) actionbar.Action {
		return actionbar.Action{Key: key.NewBinding(key.WithKeys(k), key.WithHelp(k, label)), Label: label, Run: run}
	}
	do := func(f func()) func() tea.Cmd { return func() tea.Cmd { f(); return nil } }
	var acts []actionbar.Action
	if s := a.player.State(); s.Count > 0 {
		label := "pause"
		if s.Paused || !s.Playing {
			label = "play"
		}
		acts = append(acts, act("space", label, a.togglePause))
		if s.Playing {
			acts = append(acts, act("n", "next", do(a.player.Next)), act("p", "previous", do(a.player.Previous)))
		}
	}
	if a.help {
		return append(acts, act("enter", "documentation", func() tea.Cmd { return openDocs(a.docsHere(), a.o.OpenLink) }),
			act("esc", "back", do(func() { a.help = false })))
	}
	help := act("?", "help", do(func() { a.help, a.helpAt = true, 0 }))
	if a.settings != nil {
		return append(acts, act("a", "add a library", do(a.addLibrary)),
			act("x", "remove", func() tea.Cmd { return a.settingsKey("x") }),
			act("esc", "back", func() tea.Cmd { return a.settingsKey("esc") }), help)
	}
	if a.tab == tabPlaylists {
		for _, x := range a.playlistActions() {
			acts = append(acts, act(x[0], x[1], func() tea.Cmd { _, cmd := a.playlistKeyPress(x[0]); return cmd }))
		}
	}
	if x, ok := a.toTry(a.underCursor()); ok {
		acts = append(acts, act("w", "want the album", func() tea.Cmd { return a.wishFor(x) }))
	}
	if a.tab == tabQueue {
		run := func(k string) func() tea.Cmd { return func() tea.Cmd { _, cmd := a.queueKey(k); return cmd } }
		if a.queueList.Len() > 0 {
			acts = append(acts, act("x", "remove", run("x")), act("K", "up", run("K")), act("J", "down", run("J")), act("S", "shuffle the rest", a.shuffle), act("X", "clear", run("X")))
		}
		acts = append(acts, act(".", "more", a.openMenu))
	} else if a.tab == tabSuggestions {
		run := func(k string) func() tea.Cmd { return func() tea.Cmd { _, cmd := a.newKey(k); return cmd } }
		if a.newList.Len() > 0 {
			acts = append(acts, act("w", "wishlist", run("w")), act("y", "know it", run("y")), act("x", "not interested", run("x")), act("i", "why", run("i")))
		}
		acts = append(acts, act("t", "tune", run("t")), act(".", "more", a.openMenu))
	} else {
		all := "shuffle"
		if a.tab == tabHome {
			all = "shuffle everything"
		}
		if n := len(a.marks.items); n > 0 {
			acts = append(acts, act("P", fmt.Sprintf("%d marked to playlist", n), a.addToPlaylist), act("a", "to queue", func() tea.Cmd { return a.add(false) }),
				act("A", "play them next", func() tea.Cmd { return a.add(true) }), act("m", "mark", a.mark), act("U", "unmark all", a.unmark), act("S", all, a.shuffle), act("R", "radio", a.radio))
		} else {
			acts = append(acts, act("a", "add to queue", func() tea.Cmd { return a.add(false) }), act("A", "play next", func() tea.Cmd { return a.add(true) }), act("S", all, a.shuffle), act("R", "radio", a.radio), act("P", "to playlist", a.addToPlaylist), act("m", "mark", a.mark))
		}
		acts = append(acts, act(".", "more", a.openMenu))
		label := "filter"
		if a.tab == tabSearch || a.tab == tabHome {
			label = "search"
		}
		acts = append(acts, act("/", label, a.type_))
	}
	if a.onAlbums() && len(a.shown.Copies) > 1 {
		acts = append(acts, act("c", "other copy", a.otherCopy))
	}
	if a.tab == tabAlbums {
		acts = append(acts, act("o", "order", a.changeOrder))
	}
	if len(a.shelves) > 1 {
		acts = append(acts, act("v", "view", func() tea.Cmd { return a.changeView(1) }))
	}
	return append(acts,
		act("s", "settings", func() tea.Cmd { a.settings = &settings{}; return nil }),
		help,
		act("q", "quit", a.quit))
}

// layout returns the height of the lists' panels and the widths of the
// albums and the tracks panel; a hidden one has none.
func (a *App) layout() (h, albums, tracks int) {
	if p := a.playArea(); p.on {
		return p.all, a.w, 0
	}
	w := a.w
	if c := a.column(); c.on {
		h, w = a.h-3, a.w-c.wide
	} else {
		h = max(a.h-nowH-2, 3)
	}
	if !a.onAlbums() {
		return h, w, 0
	}
	if w >= bothPanes {
		albums = w * 55 / 100
		return h, albums, w - albums
	}
	if a.pane == paneTracks {
		return h, 0, w
	}
	return h, w, 0
}

func (a *App) mouse(m tea.MouseMsg) tea.Cmd {
	msg := m.Mouse()
	var clicked, up, down bool
	switch m.(type) {
	case tea.MouseClickMsg:
		clicked = msg.Button == tea.MouseLeft
	case tea.MouseWheelMsg:
		up, down = msg.Button == tea.MouseWheelUp, msg.Button == tea.MouseWheelDown
	}
	if clicked {
		if done, cmd := a.click(msg.X, msg.Y); done {
			return cmd
		}
	}
	if a.help || a.settings != nil {
		return nil
	}
	if a.lyricsShown() {
		switch {
		case up:
			a.scrollLyrics(-3)
		case down:
			a.scrollLyrics(3)
		}
		return nil
	}
	h, aw, _ := a.layout()
	if msg.X >= a.w-a.column().wide {
		return nil
	}
	list, over := a.list(), paneAlbums
	if msg.X >= aw {
		list, over = &a.trackList, paneTracks
	}
	y := msg.Y - 2 // the header and the panel's border
	if p := a.playArea(); p.on {
		if y -= p.top; msg.X < p.left || y < 0 {
			return nil
		}
	}
	if over == paneAlbums && a.tab == tabSearch || over == paneAlbums && a.tab != tabQueue && (a.typing || a.filter.Value() != "") {
		y-- // the field
	}
	switch {
	case msg.Y < 1 || msg.Y > h:
	case up:
		list.Scroll(-3)
	case down:
		list.Scroll(3)
	case clicked && y >= 0:
		if a.typing {
			a.leaveInput()
		}
		if over == paneTracks && a.shown.ID == "" {
			return nil
		}
		a.pane = over
		list.Click(y)
	}
	return a.moved()
}

// View draws the screen.
func (a *App) View() tea.View {
	v := tea.NewView(a.Screen())
	v.AltScreen, v.MouseMode = true, tea.MouseModeCellMotion
	return v
}

// Screen returns what is shown, as text with its colours.
func (a *App) Screen() string {
	if a.w == 0 || a.h == 0 {
		return ""
	}
	if a.setup != nil && a.setup.first {
		return a.setup.view(a.w, a.h)
	}
	h, aw, tw := a.layout()
	side := a.column()
	mw := a.w - side.wide
	var middle string
	switch {
	case a.setup != nil:
		middle = a.setup.view(mw, h)
	case a.help:
		middle = a.helpView(mw, h)
	case a.settings != nil:
		middle = a.settingsView(mw, h)
	case a.tab == tabSuggestions:
		middle = a.newView(mw, h)
	case a.tab == tabHome:
		middle = a.homeView(mw, h)
	case a.tab == tabArtists && a.artist.ID == "":
		middle = a.artistsView(mw, h)
	case a.tab == tabPlaylists:
		middle = a.playlistsView(mw, h)
	case a.tab == tabSearch:
		middle = a.foundView(mw, h)
	case a.tab == tabQueue:
		middle = a.playingView(mw, h)
	case aw == 0:
		middle = a.tracksView(tw, h)
	case tw == 0:
		middle = a.albumsView(aw, h)
	default:
		middle = lipgloss.JoinHorizontal(lipgloss.Top, a.albumsView(aw, h), a.tracksView(tw, h))
	}
	if a.covered() {
		middle = a.withWindow(middle, h, aw)
	}
	if side.on {
		middle = lipgloss.JoinHorizontal(lipgloss.Top, middle, a.columnView(side, h))
	}
	parts := []string{a.header(), middle, a.nowView(), a.bottom()}
	if p := a.playArea(); side.on || p.on && p.left > 0 {
		parts[2] = a.progressRow(side.on)
	} else if p.on {
		parts = slices.Delete(parts, 2, 3)
	}
	return strings.Join(parts, "\n")
}

// covered reports whether a small window lies over the list.
func (a *App) covered() bool { return a.prompt != nil || a.picker != nil || a.menu != nil }

// withWindow lays the window over the list: below what it is about, or above
// it, so that this stays visible.
func (a *App) withWindow(under string, h, albums int) string {
	draw, w, need := a.menuView, 0, 0
	switch {
	case a.prompt != nil:
		draw, w, need = a.promptView, 70, 5
		if a.prompt.note != nil {
			need = 6 + len(a.promptNote(min(w, a.w-a.column().wide-2)))
		}
	case a.picker != nil:
		draw, w, need = a.pickerView, 64, a.picker.list.Len()+2
	default:
		w, need = max(a.menu.wide, lipgloss.Width(a.menu.title)+18)+2, a.menu.list.Len()+2
	}
	all := a.w - a.column().wide
	w, need = min(w, all-2), min(max(need, 3), h)
	x, y := (all-w)/2, (h-need)/2
	list := a.focused()
	if a.settings == nil && !a.help && list.Len() > 0 {
		row := 1 + list.CursorLine() + a.playArea().top // of the panel, with its border
		if a.tab == tabSearch || a.tab != tabQueue && a.tab != tabHome && a.tab != tabSuggestions && list != &a.trackList && a.filter.Value() != "" {
			row++ // the field
		}
		above, below := row, h-row-1
		switch most := max(above, below); {
		case need <= below:
			y = row + 1
		case need <= above:
			y = row - need
		case most < 7: // too little on either side
			need = h
			y = 0
		case most == below:
			y, need = row+1, below
		default:
			y, need = 0, above
		}
		p := a.playArea()
		x = 6 + p.left
		if list == &a.trackList {
			x += albums
		}
	}
	return overlay.Place(under, draw(w, need), max(min(x, all-w-1), 0), y)
}

// thumb is the mark for the place in a list that is drawn below other rows.
func thumb(l *treelist.Model, below int) [2]int {
	from, to := l.Thumb()
	if from == to {
		return [2]int{}
	}
	return [2]int{from + below, to + below}
}

func (a *App) fg(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// header names the screens and the libraries; ● marks the library shown, ✕
// one that can't be reached. In little space, only what is shown is named.
func (a *App) header() string {
	shown := a.view()
	var names, few, least []string // least: only what is unusual
	name := func(text string, on, failed bool) {
		switch {
		case failed && on:
			text = a.fg(a.theme.Error).Bold(true).Render("✕ " + text)
		case failed:
			text = a.fg(a.theme.Error).Render("✕ ") + a.fg(a.theme.Muted).Render(text)
		case on:
			text = a.fg(a.theme.Success).Render("● " + text)
		default:
			text = a.fg(a.theme.Muted).Render("○ " + text)
		}
		names = append(names, text)
		if on || failed {
			few = append(few, text)
		}
		if failed {
			least = append(least, text)
		}
	}
	if n := len(a.marks.items); n > 0 {
		text := a.fg(a.theme.Marked).Render("* " + describe(a.marks.items) + " marked")
		names, few = append(names, text), append(few, text)
		least = append(least, a.fg(a.theme.Marked).Render(fmt.Sprint("* ", n)))
	}
	if len(a.mixed()) > 1 {
		name("All", len(shown) > 1, false)
	}
	for _, sh := range a.shelves {
		text := sh.name()
		if sh.scanning {
			text += " (scanning)"
		}
		name(text, len(shown) == 1 && shown[0] == sh, sh.err != nil)
	}
	line := ""
	mark := " " + wordmark(a.theme) + "  "
	for _, try := range [][2]string{
		{mark + a.tabs(true), strings.Join(names, "  ")},
		{mark + a.tabs(true), strings.Join(few, "  ")},
		{mark + a.closeTabs(), strings.Join(few, "  ")},
		{a.tabs(true), strings.Join(few, "  ")},
		{a.closeTabs(), strings.Join(few, "  ")},
		{a.tabs(true), strings.Join(least, " ")},
		{a.closeTabs(), strings.Join(least, " ")},
		{a.tabs(false), strings.Join(names, "  ")},
		{a.tabs(false), strings.Join(few, "  ")},
	} {
		if try[1] == "" && len(few) > 0 {
			continue // rather the library's name than all screens
		}
		gap := a.w - lipgloss.Width(try[0]) - lipgloss.Width(try[1]) - 1
		line = try[0] + strings.Repeat(" ", max(gap, 1)) + try[1] + " "
		if gap >= 1 {
			break
		}
	}
	return ansi.Truncate(line, a.w, "")
}

// gone names the libraries shown that can't be read, or returns "".
func (a *App) gone() string {
	var names []string
	for _, sh := range a.view() {
		if sh.err != nil {
			names = append(names, sh.name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "without " + strings.Join(names, " and ") + ", which can't be read"
}

func (a *App) albumsView(w, h int) string {
	n, all := a.albumList.Len(), len(a.albums)
	title := "Albums"
	if a.artist.ID != "" {
		title, all = a.artist.Name, a.artist.Albums
	}
	counter := plural(n, "album")
	if n != all && a.filter.Value() != "" {
		counter = fmt.Sprintf("%d of %s", n, plural(all, "album"))
	}
	if a.artist.ID == "" {
		counter += ", " + a.orderName()
	}
	return a.listView(w, h, title, counter, "No album matches.")
}

// listView draws the albums or the artists, with the filter.
func (a *App) listView(w, h int, title, counter, noMatch string) string {
	iw, ih := panel.Inner(w, h)
	list := a.list()
	loading := false
	var failed error
	for _, sh := range a.view() {
		loading = loading || sh.loading
		if sh.err != nil && failed == nil {
			failed = sh.err
		}
	}
	if loading {
		counter += ", loading…"
	}
	if gone := a.gone(); gone != "" {
		counter += ", " + gone
	}
	focused := a.pane == paneAlbums && !a.covered()
	filter := ""
	if a.typing || a.filter.Value() != "" {
		a.filter.SetWidth(max(iw-4, 1))
		filter = a.fg(a.theme.Accent).Render(" / ") + a.filter.View() + "\n"
		ih--
	}
	var body string
	switch {
	case failed != nil && len(a.albums) == 0:
		body = a.middle(iw, ih, a.theme.Error, failed.Error()+"\n\nPress r to try again.")
	case len(a.albums) == 0 && loading:
		body = a.middle(iw, ih, a.theme.Muted, "Loading albums…")
	case list.Len() == 0 && len(a.albums) > 0:
		body = a.middle(iw, ih, a.theme.Muted, noMatch)
	case list.Len() == 0:
		body = a.middle(iw, ih, a.theme.Muted, "There are no albums here.")
	default:
		list.SetHeight(max(ih, 1))
		body = list.View(a.theme, iw, focused && !a.typing)
	}
	return panel.Render(a.theme, panel.Opts{Title: title, Counter: counter, Focused: focused, Thumb: thumb(list, strings.Count(filter, "\n")), Width: w, Height: h}, filter+body)
}

func (a *App) tracksView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	list, ok := a.tracks[a.trackKey(a.shown)]
	ts := list.tracks
	title, counter := "Tracks", ""
	if a.shown.ID != "" {
		title = a.shown.Title
	}
	if len(ts) > 0 {
		var length time.Duration
		for _, t := range ts {
			length += t.Length
		}
		counter = ts[0].Library + " " + ts[0].Format
		title = ansi.Truncate(title, max(iw-4-lipgloss.Width(" · "+counter), 8), "…")
		if a.shown.Year > 0 {
			counter += fmt.Sprintf(" · %d", a.shown.Year)
		}
		counter += " · " + plural(len(ts), "track") + ", " + clock(length)
	}
	focused := a.pane == paneTracks && !a.covered()
	var body string
	switch {
	case a.trackErr != nil:
		body = a.middle(iw, ih, a.theme.Error, a.trackErr.Error())
	case a.shown.ID == "":
	case !ok:
		body = a.middle(iw, ih, a.theme.Muted, "Loading tracks…")
	case len(ts) == 0:
		body = a.middle(iw, ih, a.theme.Muted, "This album has no tracks.")
	default:
		a.trackList.SetHeight(max(ih, 1))
		body = a.trackList.View(a.theme, iw, focused)
	}
	return panel.Render(a.theme, panel.Opts{Title: title, Counter: counter, Focused: focused, Thumb: thumb(&a.trackList, 0), Width: w, Height: h}, body)
}

func (a *App) middle(w, h int, c color.Color, text string) string {
	text = a.fg(c).Width(max(min(w-4, 60), 1)).Align(lipgloss.Center).Render(text)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, text)
}

func (a *App) albumRow(r treelist.Row, w int) string {
	al := r.Data.(music.Album)
	year := ""
	if al.Year > 0 {
		year = fmt.Sprint(al.Year)
	}
	if a.w < narrow {
		rest := max(w-1-2-1, 2)
		artist := rest * 2 / 5
		return " " + tint(r, a.theme.Soft, col(al.Artist, artist)) + "  " + a.withPlace(r, a.theme.Fg, al.Title, librariesOf(al), rest-artist) + " "
	}
	rest := max(w-1-2-2-4-1, 2)
	artist := rest * 2 / 5
	return " " + tint(r, a.theme.Soft, col(al.Artist, artist)) + "  " + a.withPlace(r, a.theme.Fg, al.Title, librariesOf(al), rest-artist) + "  " + tint(r, a.theme.Muted, col(year, 4)) + " "
}

func (a *App) trackRow(r treelist.Row, w int) string {
	t := r.Data.(music.Track)
	mark := "  "
	if s := a.player.State(); s.Playing && s.Track.ID == t.ID && s.Track.Library == t.Library {
		mark = "▸ "
	}
	number := ""
	if t.Number > 0 {
		number = fmt.Sprint(t.Number)
	}
	c := a.theme.Fg
	if mark != "  " {
		c = a.theme.Accent
	}
	return tint(r, c, mark) + tint(r, a.theme.Muted, rcol(number, 4)) + "  " + tint(r, c, col(t.Title, max(w-2-4-2-2-7-1, 1))) + "  " + tint(r, a.theme.Muted, rcol(clock(t.Length), 7)) + " "
}

func (a *App) nowView() string {
	s := a.player.State()
	iw, _ := panel.Inner(a.w, nowH)
	o := panel.Opts{Title: "Nothing playing", Width: a.w, Height: nowH, Footer: a.notice, FooterColor: a.theme.Fg}
	if a.isErr {
		o.FooterColor = a.theme.Error
	}
	if !s.Playing {
		hint := "Press Enter on an album or a track."
		if s.Count > 0 {
			hint = "Press space to play the queue: " + plural(s.Count, "track") + "."
			if s.Position >= time.Second {
				hint = fmt.Sprintf("Press space to go on with %s at %s.", s.Track.Title, clock(s.Position))
			}
		}
		return panel.Render(a.theme, o, a.fg(a.theme.Muted).Render(ansi.Truncate(" "+hint, iw, "…")))
	}
	o.Title = "Playing"
	switch {
	case s.Paused:
		o.Title = "Paused"
	case s.Loading:
		o.Title = "Loading"
	}
	o.Counter = fmt.Sprintf("%d of %d · %s %s", s.Index+1, s.Count, s.Track.Library, s.Track.Format)
	if what := mixName(s.Mix); what != "" { // how many there are says nothing
		o.Counter = fmt.Sprintf("%s · %s %s", what, s.Track.Library, s.Track.Format)
	}
	if s.Volume != player.MaxVolume {
		o.Counter += fmt.Sprintf(" · volume %d%%", s.Volume)
	}
	o.Counter += repeatName(s.Repeat)
	by := s.Track.Artist + " · " + s.Track.Album
	title := ansi.Truncate(s.Track.Title, max(iw-2, 0), "…")
	line := " " + a.fg(a.theme.Fg).Bold(true).Render(title)
	if left := iw - 2 - lipgloss.Width(title) - 2; left > 5 {
		line += "  " + a.fg(a.theme.Muted).Render(ansi.Truncate(by, left, "…"))
	}
	return panel.Render(a.theme, o, line+"\n "+a.progress(iw-2))
}

// progress shows the place in the track.
func (a *App) progress(w int) string {
	s := a.player.State()
	from, to := clock(s.Position), clock(s.Length)
	done := 0.0
	if s.Length > 0 {
		done = float64(s.Position) / float64(s.Length)
	}
	return from + " " + bar(a.theme, done, max(w-2-len(from)-len(to), 0)) + " " + to
}

// mixName says where music without an end comes from, or nothing.
func mixName(m player.Mix) string {
	switch {
	case len(m.Libraries) == 0:
		return ""
	case m.Like != "":
		return "radio like " + m.Like
	case m.Is():
		return "station " + m.Name()
	}
	return "shuffling " + strings.Join(m.Libraries, " + ")
}

// bottomKeys are the keys named in the bottom row: only the most useful ones.
// The menu has all.
func (a *App) bottomKeys() [][2]string {
	var ks [][2]string
	add := func(k, label string) { ks = append(ks, [2]string{k, label}) }
	s := a.player.State()
	if s.Count > 0 {
		if s.Playing && !s.Paused {
			add("space", "pause")
		} else {
			add("space", "play")
		}
	}
	switch {
	case a.help:
		add("enter", "documentation")
		add("esc", "back")
		return ks
	case a.settings != nil:
		if row := a.settings.row; row == rowTheme || row == rowServer {
			add("enter", "open")
		} else if row < rowLibraries {
			add("←→", "change")
		}
		add("a", "add a library")
		add("x", "remove")
		add("esc", "back")
		add("?", "keys")
		return ks
	}
	if a.lyricsShown() {
		add("tab", "queue")
		if a.words.last > 0 {
			add("↑↓", "scroll")
		}
		add("T", "guitar tabs")
		add("?", "keys")
		add("q", "quit")
		return ks
	}
	r, ok := a.focused().Current()
	on := any(nil)
	if ok {
		on = dataOf(r)
	}
	if h, is := r.Data.(homeRow); is && h.goOn {
		on = nil // space does it
	}
	if n := len(a.marks.items); n > 0 {
		add("P", fmt.Sprintf("%d marked to playlist", n))
		if a.tab != tabQueue {
			add("a", "to queue")
		}
		add("U", "unmark")
		on = nil
	}
	switch on.(type) {
	case music.Album, music.Station, music.Playlist:
		add("enter", "play")
	case music.Track:
		if a.tab == tabQueue {
			add("enter", "play from here")
			if a.playArea().on {
				add("tab", "lyrics")
			}
			add("x", "remove")
		} else {
			add("enter", "play")
		}
	case music.Artist:
		add("enter", "albums")
	case newRow:
		add("enter", "open")
		add("w", "wishlist")
		add("x", "not interested")
		add("i", "why")
	case newStation:
		add("enter", "choose")
	case moreRows:
		add("enter", "show them")
	}
	if a.tab == tabPlaylists && len(a.marks.items) == 0 {
		if _, is := on.(music.Track); is {
			add("x", "remove")
		} else {
			add("N", "new playlist")
		}
	}
	if _, try := a.toTry(a.underCursor()); try {
		if _, is := on.(newRow); !is {
			add("w", "want the album")
		}
	} else if len(ks) < 3 {
		switch on.(type) {
		case music.Album, music.Track:
			add("a", "add to queue")
		}
	}
	add(".", "all actions")
	switch a.tab {
	case tabQueue, tabSuggestions:
	case tabHome, tabSearch:
		add("/", "search")
	default:
		add("/", "filter")
	}
	add("?", "keys")
	add("q", "quit")
	return ks
}

func (a *App) bottom() string {
	if a.setup != nil {
		return a.fg(a.theme.Muted).Render(col(" enter next  ↑↓ move  esc cancel", a.w))
	}
	if a.prompt != nil || a.picker != nil || a.menu != nil {
		return a.fg(a.theme.Muted).Render(col(a.hint(), a.w))
	}
	if a.typing {
		hint := " enter to the list  esc clear and back"
		if a.tab == tabSearch {
			hint = " tab to the results  esc back"
		}
		return a.fg(a.theme.Muted).Render(col(hint, a.w))
	}
	b := a.bottomBar()
	return b.View(a.theme, a.w)
}

func (a *App) bottomBar() actionbar.Model {
	var b actionbar.Model
	var acts []actionbar.Action
	for _, k := range a.bottomKeys() {
		acts = append(acts, actionbar.Action{Key: key.NewBinding(key.WithKeys(k[0]), key.WithHelp(k[0], k[1])), Label: k[1]})
	}
	b.SetActions(acts)
	return b
}
