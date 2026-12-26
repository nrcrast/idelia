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
	Open   func(config.Library) (music.Library, error)
	Player Player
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
)

// shelf is one library and what is known of it.
type shelf struct {
	cfg     config.Library
	lib     music.Library
	albums  []music.Album
	loading bool
	err     error
	gen     int // changes when it is loaded again
	ctx     context.Context
	cancel  context.CancelFunc
}

func (s *shelf) name() string { return s.cfg.Name }

// tracklist is the tracks of the copy of an album that is used.
type tracklist struct {
	copy   int
	tracks []music.Track
}

// App is the program's model.
type App struct {
	o     Options
	theme theme.Theme
	setup *setup // nil once there is a library
	w, h  int

	shelves  []*shelf
	player   Player
	settings *settings // nil when not shown

	albums []music.Album // of the view, before the filter
	filter textinput.Model
	typing bool // the filter has focus

	pane      pane
	albumList treelist.Model
	trackList treelist.Model
	shown     music.Album // whose tracks are listed; without an ID if none
	settleSeq int
	gen       int                  // changes when the tracks are forgotten
	tracks    map[string]tracklist // by trackKey
	asked     map[string]bool      // on their way, by trackKey
	forced    map[string]int       // copies the user picked, by album ID
	trackErr  error
	playWhen  string // the trackKey to play once it is here

	notice   string
	isErr    bool
	noticeID int
	seenID   int // the player's last notice
}

// New returns the program's model.
func New(o Options) (*App, error) {
	th, _ := theme.Get(o.Config.Theme)
	a := &App{o: o, theme: th, player: o.Player, forced: map[string]int{}}
	a.forgetTracks()
	a.filter = textinput.New()
	a.filter.Prompt, a.filter.CharLimit = "", 100
	if o.Static {
		a.filter.Cursor.SetMode(cursor.CursorStatic)
	}
	a.albumList = treelist.New(a.albumRow)
	a.trackList = treelist.New(a.trackRow)
	a.albumList.Flat, a.trackList.Flat = true, true
	for _, l := range o.Config.Libraries {
		if err := a.open(l); err != nil {
			return nil, err
		}
	}
	if len(a.shelves) == 0 {
		a.setup = newSetup(th, true, o.Static)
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
func (a *App) Init() tea.Cmd { return tea.Batch(a.reload(), a.waitPlayer(), textinput.Blink) }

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
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return a, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		if a.setup != nil {
			done, cmd := a.setup.key(msg)
			if done == setupLeft {
				if a.setup.first {
					return a, tea.Quit
				}
				a.setup = nil
			}
			return a, cmd
		}
		return a, a.key(msg)
	case checkedMsg:
		if a.setup == nil || !a.setup.checked(msg) {
			return a, nil
		}
		return a, a.finishSetup(msg.lib)
	}
	switch msg := msg.(type) {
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
		if a.setup == nil && a.settings == nil {
			return a, a.mouse(msg)
		}
	default:
		if a.setup != nil {
			return a, a.setup.input(msg)
		}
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
			sh.albums = nil // they can't be played
		}
	} else {
		cmd = nextAlbums(sh.ctx, m.next)
	}
	top := a.albumList.AtTop()
	a.arrange()
	if top {
		a.albumList.Top()
	}
	return tea.Batch(cmd, a.moved())
}

// view returns the shelves shown.
func (a *App) view() []*shelf {
	for _, sh := range a.shelves {
		if sh.name() == a.o.Config.View {
			return []*shelf{sh}
		}
	}
	return a.shelves
}

// changeView shows the next library, or all of them.
func (a *App) changeView(by int) tea.Cmd {
	names := []string{""}
	at := 0
	for i, sh := range a.shelves {
		names = append(names, sh.name())
		if sh.name() == a.o.Config.View {
			at = i + 1
		}
	}
	c := a.o.Config
	c.View = names[(at+by+len(names))%len(names)]
	_, cmd := a.save(c)
	a.o.Config = c // even if it won't be remembered
	a.pane = paneAlbums
	a.arrange()
	return tea.Batch(cmd, a.moved())
}

// arrange makes the list of albums of the view.
func (a *App) arrange() {
	var lists []music.List
	for _, sh := range a.view() {
		lists = append(lists, music.List{Library: sh.name(), Albums: sh.albums})
	}
	a.albums = music.Merge(lists...)
	a.refilter()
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
	a.tracks, a.asked, a.playWhen, a.trackErr = map[string]tracklist{}, map[string]bool{}, "", nil
	a.settleSeq++
	a.shown = music.Album{}
}

// moved is called when the cursor may be on another album: it shows that
// album's tracks, loading them once the cursor rests.
func (a *App) moved() tea.Cmd {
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
		gs[i] = treelist.Group{ID: t.ID, Data: t}
	}
	a.trackList.SetGroups(gs)
}

// fetchTracks loads the tracks of the shown album, unless they are here or
// on their way.
func (a *App) fetchTracks() tea.Cmd {
	al := a.shown
	k := a.trackKey(al)
	if _, ok := a.tracks[k]; ok || al.ID == "" || a.asked[k] {
		return nil
	}
	a.asked[k], a.trackErr = true, nil
	libs := map[string]music.Library{}
	for _, sh := range a.shelves {
		libs[sh.name()] = sh.lib
	}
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
	play := a.playWhen == m.key
	if play {
		a.playWhen = ""
	}
	shown := a.shown.ID != "" && m.key == a.trackKey(a.shown)
	if m.err != nil {
		if shown {
			a.trackErr = m.err
		}
		if play {
			return a.say("Can't play the album: "+m.err.Error(), true)
		}
		return nil
	}
	a.tracks[m.key] = tracklist{m.copy, m.tracks}
	if shown {
		a.listTracks()
	}
	if play {
		return a.play(m.tracks, 0)
	}
	return nil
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
		return a.play(a.tracks[a.trackKey(a.shown)].tracks, a.trackList.Cursor())
	}
	if a.shown.ID == "" {
		return nil
	}
	k := a.trackKey(a.shown)
	a.playWhen = ""
	if l, ok := a.tracks[k]; ok {
		return a.play(l.tracks, 0)
	}
	a.playWhen = k
	return a.fetchTracks()
}

func (a *App) focusTracks() tea.Cmd {
	if a.shown.ID == "" {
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
	if a.settings != nil {
		return a.settingsKey(msg.String())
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
	if a.settings != nil {
		return append(acts, act("a", "a", "add a library", do(a.addLibrary)),
			act("x", "x", "remove", func() tea.Cmd { return a.settingsKey("x") }),
			act("esc", "esc", "back", func() tea.Cmd { return a.settingsKey("esc") }))
	}
	if len(a.shelves) > 1 {
		acts = append(acts, act("v", "v", "view", func() tea.Cmd { return a.changeView(1) }))
	}
	if len(a.shown.Copies) > 1 {
		acts = append(acts, act("c", "c", "other copy", a.otherCopy))
	}
	return append(acts,
		act("/", "/", "filter", func() tea.Cmd {
			a.typing, a.pane = true, paneAlbums
			return a.filter.Focus()
		}),
		act("s", "s", "settings", func() tea.Cmd { a.settings = &settings{}; return nil }),
		act("r", "r", "reload", a.reload),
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
		if over == paneTracks && a.shown.ID == "" {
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
	if a.setup != nil && a.setup.first {
		return a.setup.view(a.w, a.h)
	}
	h, aw, tw := a.layout()
	var middle string
	switch {
	case a.setup != nil:
		middle = a.setup.view(a.w, h)
	case a.settings != nil:
		middle = a.settingsView(a.w, h)
	case aw == 0:
		middle = a.tracksView(tw, h)
	case tw == 0:
		middle = a.albumsView(aw, h)
	default:
		middle = lipgloss.JoinHorizontal(lipgloss.Top, a.albumsView(aw, h), a.tracksView(tw, h))
	}
	return strings.Join([]string{a.header(), middle, a.nowView(), a.bottom()}, "\n")
}

func (a *App) fg(c lipgloss.TerminalColor) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// header names the libraries; ● marks what is shown, ✕ what can't be reached.
func (a *App) header() string {
	left := " " + wordmark(a.theme)
	shown := a.view()
	var names []string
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
	}
	if len(a.shelves) > 1 {
		name("All", len(shown) > 1, false)
	}
	for _, sh := range a.shelves {
		name(sh.name(), len(shown) == 1 && shown[0] == sh, sh.err != nil)
	}
	right := strings.Join(names, "  ")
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
	focused := a.pane == paneAlbums
	filter := ""
	if a.typing || a.filter.Value() != "" {
		a.filter.Width = max(iw-4, 1)
		filter = a.fg(a.theme.Accent).Render(" / ") + a.filter.View() + "\n"
		ih--
	}
	var body string
	switch {
	case failed != nil && len(a.albums) == 0:
		body = a.middle(iw, ih, a.theme.Error, failed.Error()+"\n\nPress r to try again.")
	case len(a.albums) == 0 && loading:
		body = a.middle(iw, ih, a.theme.Muted, "Loading albums…")
	case n == 0 && len(a.albums) > 0:
		body = a.middle(iw, ih, a.theme.Muted, "No album matches.")
	case n == 0:
		body = a.middle(iw, ih, a.theme.Muted, "There are no albums here.")
	default:
		a.albumList.SetHeight(max(ih, 1))
		body = a.albumList.View(a.theme, iw, focused && !a.typing)
	}
	return panel.Render(a.theme, panel.Opts{Title: "Albums", Counter: counter, Focused: focused, Width: w, Height: h}, filter+body)
}

func (a *App) tracksView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	list, ok := a.tracks[a.trackKey(a.shown)]
	ts := list.tracks
	counter := a.shown.Title
	if a.shown.Year > 0 {
		counter += fmt.Sprintf(" (%d)", a.shown.Year)
	}
	// Where the tracks come from goes first, so that a long title can't hide
	// it.
	if len(ts) > 0 {
		counter = ts[0].Library + " " + ts[0].Format + " · " + counter
	}
	focused := a.pane == paneTracks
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
	where, whereW := "", 0
	if len(a.view()) > 1 {
		var in []string
		for _, c := range al.Copies {
			if !slices.Contains(in, c.Library) {
				in = append(in, c.Library)
			}
		}
		need := -3
		for _, sh := range a.shelves {
			need += 3 + lipgloss.Width(sh.name())
		}
		where, whereW = strings.Join(in, " + "), min(need, w/3, 30)
		where = "  " + col(where, whereW)
		whereW += 2
	}
	rest := max(w-1-2-2-4-whereW-1, 2)
	artist := rest * 2 / 5
	return " " + col(al.Artist, artist) + "  " + col(al.Title, rest-artist) + "  " + col(year, 4) + where + " "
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
	o.Counter = fmt.Sprintf("%d of %d · %s %s", s.Index+1, s.Count, s.Track.Library, s.Track.Format)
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
	if a.setup != nil {
		return a.fg(a.theme.Muted).Render(col(" enter next  ↑↓ move  esc cancel", a.w))
	}
	var b actionbar.Model
	b.SetActions(a.actions())
	return b.View(a.theme, a.w)
}
