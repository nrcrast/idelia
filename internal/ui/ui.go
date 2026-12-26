// Package ui is idelia's terminal interface.
package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/ui/actionbar"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/theme"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

const (
	// bothPanes is the narrowest screen that shows albums and tracks side
	// by side.
	bothPanes = 90
	// nowH is the height of the now-playing panel.
	nowH = 4
	// settle is how long the cursor rests on an album before its tracks are
	// loaded.
	settle = 150 * time.Millisecond

	noticeTime = 8 * time.Second
)

// Player is what plays (see player.Player).
type Player interface {
	Play(queue []music.Track, start int) error
	TogglePause()
	Next()
	Previous()
	State() player.State
	Changed() <-chan struct{}
}

// Options configures the interface.
type Options struct {
	Config config.Config
	Save   func(config.Config) error
	// Open returns the library and the player for a config with one.
	Open func(config.Config) (music.Library, Player, error)
	// Static stops cursors blinking, for tests.
	Static bool
}

type pane int

const (
	paneAlbums pane = iota
	paneTracks
)

type (
	albumsMsg struct {
		gen    int
		albums []music.Album
		next   <-chan albumsMsg // nil after the last part
		err    error
	}
	settledMsg struct{ seq int }
	tracksMsg  struct {
		gen    int
		album  string
		tracks []music.Track
		err    error
	}
	playerMsg       struct{}
	noticeTimeupMsg struct{ id int }
)

// App is the program's model.
type App struct {
	o     Options
	theme theme.Theme
	setup *setup // nil once there is a library
	w, h  int

	lib    music.Library
	player Player
	gen    int // changes when the library is loaded again
	stop   context.CancelFunc
	ctx    context.Context

	albums  []music.Album
	loading bool
	loadErr error
	filter  textinput.Model
	typing  bool // the filter has focus

	pane      pane
	albumList treelist.Model
	trackList treelist.Model
	shown     string // the album whose tracks are listed
	settleSeq int
	tracks    map[string][]music.Track // by album
	asked     map[string]bool          // albums whose tracks are on their way
	trackErr  error
	playWhen  string // the album to play once its tracks are here

	notice   string
	isErr    bool
	noticeID int
	seenID   int // the player's last notice
}

// New returns the program's model.
func New(o Options) (*App, error) {
	th, _ := theme.Get(o.Config.Theme)
	a := &App{o: o, theme: th}
	a.filter = textinput.New()
	a.filter.Prompt, a.filter.CharLimit = "", 100
	if o.Static {
		a.filter.Cursor.SetMode(cursor.CursorStatic)
	}
	a.albumList = treelist.New(a.albumRow)
	a.trackList = treelist.New(a.trackRow)
	a.albumList.Flat, a.trackList.Flat = true, true
	if len(o.Config.Libraries) == 0 {
		a.setup = newSetup(th, o.Static)
		return a, nil
	}
	return a, a.open(o.Config)
}

func (a *App) open(c config.Config) error {
	lib, p, err := a.o.Open(c)
	if err != nil {
		return err
	}
	a.lib, a.player, a.setup = lib, p, nil
	return nil
}

// Init starts loading.
func (a *App) Init() tea.Cmd {
	if a.setup != nil {
		return textinput.Blink
	}
	return tea.Batch(a.load(), a.waitPlayer())
}

func (a *App) waitPlayer() tea.Cmd {
	ch := a.player.Changed()
	return func() tea.Msg { <-ch; return playerMsg{} }
}

// load reads the library's albums, from the start.
func (a *App) load() tea.Cmd {
	if a.stop != nil {
		a.stop()
	}
	a.ctx, a.stop = context.WithCancel(context.Background())
	a.gen++
	a.albums, a.loading, a.loadErr, a.trackErr = nil, true, nil, nil
	a.tracks, a.asked, a.playWhen = map[string][]music.Track{}, map[string]bool{}, ""
	a.refilter()
	ch, ctx, gen, lib := make(chan albumsMsg), a.ctx, a.gen, a.lib
	go func() {
		send := func(m albumsMsg) {
			select {
			case ch <- m:
			case <-ctx.Done():
			}
		}
		err := lib.Albums(ctx, func(p []music.Album) { send(albumsMsg{gen: gen, albums: p, next: ch}) })
		send(albumsMsg{gen: gen, err: err})
	}()
	return a.nextAlbums(ch)
}

func (a *App) nextAlbums(ch <-chan albumsMsg) tea.Cmd {
	ctx := a.ctx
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
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		if a.setup != nil {
			a.setup.w, a.setup.h = a.w, a.h
		}
		return a, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		if a.setup != nil {
			return a, a.setup.key(msg)
		}
		return a, a.key(msg)
	case signedInMsg:
		if a.setup == nil || !a.setup.signedIn(msg) {
			return a, nil
		}
		return a, a.finishSetup(msg.lib)
	}
	if a.setup != nil {
		return a, a.setup.input(msg)
	}
	switch msg := msg.(type) {
	case albumsMsg:
		if msg.gen != a.gen {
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
	case playerMsg:
		cmd := a.waitPlayer()
		if s := a.player.State(); s.NoticeID != a.seenID {
			a.seenID = s.NoticeID
			cmd = tea.Batch(cmd, a.say(s.Notice, true))
		}
		return a, cmd
	case noticeTimeupMsg:
		if msg.id == a.noticeID {
			a.notice = ""
		}
	case tea.MouseMsg:
		return a, a.mouse(msg)
	default:
		if a.typing {
			var cmd tea.Cmd
			a.filter, cmd = a.filter.Update(msg)
			return a, cmd
		}
	}
	return a, nil
}

func (a *App) finishSetup(l config.Library) tea.Cmd {
	c := a.o.Config
	c.Libraries = append(slices.Clone(c.Libraries), l)
	if err := a.o.Save(c); err != nil {
		a.setup.say("Signed in, but the settings can't be saved: "+err.Error(), true)
		return nil
	}
	a.o.Config = c
	if err := a.open(c); err != nil {
		a.setup.say(err.Error(), true)
		return nil
	}
	return a.Init()
}

func (a *App) say(text string, isErr bool) tea.Cmd {
	a.notice, a.isErr = text, isErr
	a.noticeID++
	id := a.noticeID
	return tea.Tick(noticeTime, func(time.Time) tea.Msg { return noticeTimeupMsg{id} })
}

func (a *App) gotAlbums(m albumsMsg) tea.Cmd {
	a.albums = append(a.albums, m.albums...)
	if m.next == nil {
		a.loading, a.loadErr = false, m.err
	}
	a.refilter()
	cmd := a.moved()
	if m.next != nil {
		cmd = tea.Batch(cmd, a.nextAlbums(m.next))
	}
	return cmd
}

// refilter lists the albums that match the filter: each of its words is in
// the artist or the title.
func (a *App) refilter() {
	words := strings.Fields(music.Fold(a.filter.Value()))
	gs := make([]treelist.Group, 0, len(a.albums))
	for _, al := range a.albums {
		if len(words) > 0 {
			text := music.Fold(al.Artist + " " + al.Title)
			if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
				continue
			}
		}
		gs = append(gs, treelist.Group{ID: al.ID, Data: al})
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

// moved is called when the cursor may be on another album: it shows that
// album's tracks, loading them once the cursor rests.
func (a *App) moved() tea.Cmd {
	al, ok := a.album()
	if !ok || al.ID == a.shown {
		if !ok {
			a.shown = ""
			a.listTracks()
		}
		return nil
	}
	a.shown, a.trackErr = al.ID, nil
	a.listTracks()
	a.trackList.Top()
	if _, ok := a.tracks[al.ID]; ok {
		return nil
	}
	a.settleSeq++
	seq := a.settleSeq
	return tea.Tick(settle, func(time.Time) tea.Msg { return settledMsg{seq} })
}

func (a *App) listTracks() {
	ts := a.tracks[a.shown]
	gs := make([]treelist.Group, len(ts))
	for i, t := range ts {
		gs[i] = treelist.Group{ID: t.ID, Data: t}
	}
	a.trackList.SetGroups(gs)
}

// fetchTracks loads the tracks of the shown album, unless they are here or
// on their way.
func (a *App) fetchTracks() tea.Cmd {
	id := a.shown
	if _, ok := a.tracks[id]; ok || id == "" || a.asked[id] {
		return nil
	}
	a.asked[id], a.trackErr = true, nil
	ctx, gen, lib := a.ctx, a.gen, a.lib
	return func() tea.Msg {
		ts, err := lib.Tracks(ctx, id)
		return tracksMsg{gen, id, ts, err}
	}
}

func (a *App) gotTracks(m tracksMsg) tea.Cmd {
	delete(a.asked, m.album)
	play := a.playWhen == m.album
	if play {
		a.playWhen = ""
	}
	if m.err != nil {
		if m.album == a.shown {
			a.trackErr = m.err
		}
		if play {
			return a.say("Can't play the album: "+m.err.Error(), true)
		}
		return nil
	}
	a.tracks[m.album] = m.tracks
	if m.album == a.shown {
		a.listTracks()
	}
	if play {
		return a.play(m.tracks, 0)
	}
	return nil
}

func (a *App) play(ts []music.Track, i int) tea.Cmd {
	if len(ts) == 0 {
		return a.say("That album has no tracks", true)
	}
	if err := a.player.Play(ts, i); err != nil {
		return a.say(err.Error(), true)
	}
	return nil
}

// enter plays what is under the cursor.
func (a *App) enter() tea.Cmd {
	if a.pane == paneTracks {
		return a.play(a.tracks[a.shown], a.trackList.Cursor())
	}
	al, ok := a.album()
	if !ok {
		return nil
	}
	a.playWhen = ""
	if ts, ok := a.tracks[al.ID]; ok {
		return a.play(ts, 0)
	}
	a.playWhen = al.ID
	return a.fetchTracks()
}

func (a *App) focusTracks() tea.Cmd {
	if a.shown == "" {
		return nil
	}
	a.pane = paneTracks
	return a.fetchTracks()
}

func (a *App) key(msg tea.KeyMsg) tea.Cmd {
	if a.typing {
		switch msg.Type {
		case tea.KeyEsc:
			a.filter.SetValue("")
			a.leaveFilter()
		case tea.KeyEnter, tea.KeyDown:
			a.leaveFilter()
			return nil
		default:
			var cmd tea.Cmd
			a.filter, cmd = a.filter.Update(msg)
			a.refilter()
			return tea.Batch(cmd, a.moved())
		}
		a.refilter()
		return a.moved()
	}
	for _, act := range a.actions() {
		if key.Matches(msg, act.Key) {
			return act.Exec()
		}
	}
	list := &a.albumList
	if a.pane == paneTracks {
		list = &a.trackList
	}
	switch msg.String() {
	case "enter":
		return a.enter()
	case "right", "l":
		return a.focusTracks()
	case "left", "h":
		a.pane = paneAlbums
	case "esc":
		if a.pane == paneTracks {
			a.pane = paneAlbums
			return nil
		}
		a.filter.SetValue("")
		a.refilter()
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

func (a *App) leaveFilter() {
	a.typing = false
	a.filter.Blur()
}

func (a *App) actions() []actionbar.Action {
	act := func(k, shown, label string, run func() tea.Cmd) actionbar.Action {
		return actionbar.Action{Key: key.NewBinding(key.WithKeys(k), key.WithHelp(shown, label)), Label: label, Run: run}
	}
	do := func(f func()) func() tea.Cmd { return func() tea.Cmd { f(); return nil } }
	var acts []actionbar.Action
	if s := a.player.State(); s.Playing {
		label := "pause"
		if s.Paused {
			label = "play"
		}
		acts = append(acts, act(" ", "space", label, do(a.player.TogglePause)),
			act("n", "n", "next", do(a.player.Next)), act("p", "p", "previous", do(a.player.Previous)))
	}
	return append(acts,
		act("/", "/", "filter", func() tea.Cmd {
			a.typing, a.pane = true, paneAlbums
			return a.filter.Focus()
		}),
		act("r", "r", "reload", a.load),
		act("q", "q", "quit", func() tea.Cmd { return tea.Quit }))
}

// layout returns the height of the lists' panels and the widths of the
// albums and the tracks panel; a hidden one has none.
func (a *App) layout() (h, albums, tracks int) {
	h = max(a.h-nowH-2, 3)
	if a.w >= bothPanes {
		albums = a.w * 55 / 100
		return h, albums, a.w - albums
	}
	if a.pane == paneTracks {
		return h, 0, a.w
	}
	return h, a.w, 0
}

func (a *App) mouse(msg tea.MouseMsg) tea.Cmd {
	h, aw, _ := a.layout()
	list, over := &a.albumList, paneAlbums
	if msg.X >= aw {
		list, over = &a.trackList, paneTracks
	}
	y := msg.Y - 2 // the header and the panel's border
	switch {
	case msg.Y < 1 || msg.Y > h:
	case msg.Button == tea.MouseButtonWheelUp:
		list.Scroll(-3)
	case msg.Button == tea.MouseButtonWheelDown:
		list.Scroll(3)
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && y >= 0:
		if a.typing {
			a.leaveFilter()
		}
		if over == paneTracks && a.shown == "" {
			return nil
		}
		a.pane = over
		list.Click(y)
	}
	return a.moved()
}

// View draws the screen.
func (a *App) View() string {
	if a.w == 0 || a.h == 0 {
		return ""
	}
	if a.setup != nil {
		return a.setup.view()
	}
	h, aw, tw := a.layout()
	var panes []string
	if aw > 0 {
		panes = append(panes, a.albumsView(aw, h))
	}
	if tw > 0 {
		panes = append(panes, a.tracksView(tw, h))
	}
	return strings.Join([]string{a.header(), lipgloss.JoinHorizontal(lipgloss.Top, panes...), a.nowView(), a.bottom()}, "\n")
}

func (a *App) fg(c lipgloss.TerminalColor) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

func (a *App) header() string {
	left, right := " "+wordmark(a.theme), a.fg(a.theme.Success).Render("● "+a.lib.Name())
	if a.loadErr != nil {
		right = a.fg(a.theme.Error).Render("✕ " + a.lib.Name())
	}
	gap := max(a.w-lipgloss.Width(left)-lipgloss.Width(right)-1, 1)
	return ansi.Truncate(left+strings.Repeat(" ", gap)+right+" ", a.w, "")
}

func (a *App) albumsView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	n := a.albumList.Len()
	counter := plural(n, "album")
	if n != len(a.albums) {
		counter = fmt.Sprintf("%d of %s", n, plural(len(a.albums), "album"))
	}
	if a.loading {
		counter += ", loading…"
	}
	focused := a.pane == paneAlbums
	filter := ""
	if a.typing || a.filter.Value() != "" {
		a.filter.Width = max(iw-4, 1)
		filter = a.fg(a.theme.Accent).Render(" / ") + a.filter.View() + "\n"
		ih--
	}
	var body string
	switch {
	case a.loadErr != nil && n == 0:
		body = a.middle(iw, ih, a.theme.Error, a.loadErr.Error()+"\n\nPress r to try again.")
	case n == 0 && a.loading:
		body = a.middle(iw, ih, a.theme.Muted, "Loading albums…")
	case n == 0 && len(a.albums) > 0:
		body = a.middle(iw, ih, a.theme.Muted, "No album matches.")
	case n == 0:
		body = a.middle(iw, ih, a.theme.Muted, "This library has no albums.")
	default:
		a.albumList.SetHeight(max(ih, 1))
		body = a.albumList.View(a.theme, iw, focused && !a.typing)
	}
	return panel.Render(a.theme, panel.Opts{Title: "Albums", Counter: counter, Focused: focused, Width: w, Height: h}, filter+body)
}

func (a *App) tracksView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	al, _ := a.album()
	counter := al.Title
	if al.Year > 0 {
		counter += fmt.Sprintf(" (%d)", al.Year)
	}
	focused := a.pane == paneTracks
	var body string
	switch ts, ok := a.tracks[a.shown]; {
	case a.trackErr != nil:
		body = a.middle(iw, ih, a.theme.Error, a.trackErr.Error())
	case a.shown == "":
	case !ok:
		body = a.middle(iw, ih, a.theme.Muted, "Loading tracks…")
	case len(ts) == 0:
		body = a.middle(iw, ih, a.theme.Muted, "This album has no tracks.")
	default:
		a.trackList.SetHeight(max(ih, 1))
		body = a.trackList.View(a.theme, iw, focused)
	}
	return panel.Render(a.theme, panel.Opts{Title: "Tracks", Counter: counter, Focused: focused, Width: w, Height: h}, body)
}

func (a *App) middle(w, h int, c lipgloss.TerminalColor, text string) string {
	text = a.fg(c).Width(max(min(w-4, 60), 1)).Align(lipgloss.Center).Render(text)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, text)
}

func (a *App) albumRow(r treelist.Row, w int) string {
	al := r.Data.(music.Album)
	year := ""
	if al.Year > 0 {
		year = fmt.Sprint(al.Year)
	}
	rest := max(w-1-2-2-4-1, 2)
	artist := rest * 2 / 5
	return " " + col(al.Artist, artist) + "  " + col(al.Title, rest-artist) + "  " + col(year, 4) + " "
}

func (a *App) trackRow(r treelist.Row, w int) string {
	t := r.Data.(music.Track)
	mark := "  "
	if s := a.player.State(); s.Playing && s.Track.ID == t.ID {
		mark = "▸ "
	}
	number := ""
	if t.Number > 0 {
		number = fmt.Sprint(t.Number)
	}
	if t.Disc > 1 {
		number = fmt.Sprintf("%d-%s", t.Disc, number)
	}
	return mark + rcol(number, 4) + "  " + col(t.Title, max(w-2-4-2-2-7-1, 1)) + "  " + rcol(clock(t.Length), 7) + " "
}

func (a *App) nowView() string {
	s := a.player.State()
	iw, _ := panel.Inner(a.w, nowH)
	o := panel.Opts{Title: "Nothing playing", Width: a.w, Height: nowH}
	if !s.Playing {
		return panel.Render(a.theme, o, a.fg(a.theme.Muted).Render(" Press Enter on an album or a track."))
	}
	o.Title = "Playing"
	switch {
	case s.Paused:
		o.Title = "Paused"
	case s.Loading:
		o.Title = "Loading"
	}
	o.Counter = fmt.Sprintf("%d of %d · %s", s.Index+1, s.Count, a.lib.Name())
	by := s.Track.Artist + " · " + s.Track.Album
	title := ansi.Truncate(s.Track.Title, max(iw-2, 0), "…")
	line := " " + a.fg(a.theme.Fg).Bold(true).Render(title)
	if left := iw - 2 - lipgloss.Width(title) - 2; left > 5 {
		line += "  " + a.fg(a.theme.Muted).Render(ansi.Truncate(by, left, "…"))
	}
	from, to := clock(s.Position), clock(s.Length)
	done := 0.0
	if s.Length > 0 {
		done = float64(s.Position) / float64(s.Length)
	}
	w := max(iw-4-len(from)-len(to), 0)
	return panel.Render(a.theme, o, line+"\n "+from+" "+bar(a.theme, done, w)+" "+to)
}

func (a *App) bottom() string {
	if a.notice != "" {
		c := a.theme.Muted
		if a.isErr {
			c = a.theme.Error
		}
		return a.fg(c).Render(col(" "+a.notice, a.w))
	}
	var b actionbar.Model
	b.SetActions(a.actions())
	return b.View(a.theme, a.w)
}
