package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

const (
	// playlistTime is how long the server may take for a playlist. Some have
	// ten thousand tracks.
	playlistTime = 60 * time.Second
	// quitTime is how long quitting waits for changes to be saved.
	quitTime = 10 * time.Second
)

// playlists is the state of the playlist screen. Playlists are known by
// playlistKey.
type playlists struct {
	lists    map[string][]music.Playlist // by library
	failed   map[string]error
	waiting  map[string]bool
	open     string // whose tracks are listed; empty for the list of playlists
	tracks   map[string][]music.Track
	asked    map[string]int  // changes when an answer with tracks is out of date
	trust    map[string]bool // changed by idelia itself, so what is here is right
	edits    map[string]*playlistEdit
	agreed   map[string]bool // the user knows that tracks without a file get lost
	changing int             // other changes on their way
	confirm  string          // what the same key does when pressed again
	again    string          // what is added although the playlist has it
	undo     []music.Track   // of the open one, before the last change
	canUndo  bool
}

// playlistEdit is a change on its way to the server.
type playlistEdit struct {
	was    []string // the server's list
	gone   int      // tracks without a file, which get lost
	seq    int
	saving bool
	more   bool // changed again while saving
}

// playlistRow is a track of the open playlist.
type playlistRow struct {
	music.Track
	at int
}

type (
	playlistsMsg struct {
		library string
		list    []music.Playlist
		err     error
	}
	playlistMsg struct {
		key    string
		asked  int
		tracks []music.Track
		err    error
		what   []use // what to do with them
		wish   int
	}
	savePlaylistMsg struct {
		key string
		seq int
	}
	savedPlaylistMsg struct {
		key string
		now []string
		err error
	}
	// playlistDoneMsg is the result of any other change.
	playlistDoneMsg struct {
		library, text string
		err           error
		items         []any // that were added
	}
	quitMsg struct{}
)

func newPlaylists() playlists {
	return playlists{lists: map[string][]music.Playlist{}, failed: map[string]error{}, waiting: map[string]bool{}, tracks: map[string][]music.Track{},
		asked: map[string]int{}, trust: map[string]bool{}, edits: map[string]*playlistEdit{}, agreed: map[string]bool{}}
}

// saved reports whether no change is on its way.
func (p *playlists) saved() bool { return len(p.edits) == 0 && p.changing == 0 }

func playlistKey(p music.Playlist) string { return p.Library + "\x00" + p.ID }

// keeper returns the library with that name if it keeps playlists, or nil.
func (a *App) keeper(library string) music.Playlists {
	for _, sh := range a.shelves {
		if l, ok := sh.lib.(music.Playlists); ok && sh.name() == library {
			return l
		}
	}
	return nil
}

// playlist returns what is known of a playlist.
func (a *App) playlist(key string) (music.Playlist, bool) {
	library, _, _ := strings.Cut(key, "\x00")
	for _, p := range a.pl.lists[library] {
		if playlistKey(p) == key {
			return p, true
		}
	}
	return music.Playlist{}, false
}

// loadPlaylists reads the names of the playlists again.
func (a *App) loadPlaylists(libraries ...string) tea.Cmd {
	var cmds []tea.Cmd
	for _, name := range a.homes(libraries) {
		l := a.keeper(name)
		if l == nil {
			continue
		}
		a.pl.waiting[name] = true
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), playlistTime)
			defer cancel()
			ps, err := l.Playlists(ctx)
			return playlistsMsg{name, ps, err}
		})
	}
	return tea.Batch(cmds...)
}

func (a *App) viewNames() []string {
	var out []string
	for _, sh := range a.view() {
		out = append(out, sh.name())
	}
	return out
}

func (a *App) gotPlaylists(m playlistsMsg) tea.Cmd {
	delete(a.pl.waiting, m.library)
	delete(a.pl.failed, m.library)
	if m.err != nil {
		a.pl.failed[m.library] = m.err
		a.showPlaylists()
		if a.isErr && a.notice != "" {
			return nil // such as why a change failed, which tells more
		}
		return a.say(m.library+": "+m.err.Error(), true)
	}
	old := a.pl.lists[m.library]
	a.pl.lists[m.library] = m.list
	var cmd tea.Cmd
	for _, p := range old {
		k := playlistKey(p)
		now, there := a.playlist(k)
		same := there && now.Tracks == p.Tracks && now.Changed.Equal(p.Changed)
		if same || a.pl.edits[k] != nil {
			continue
		}
		if ours := a.pl.trust[k]; ours {
			delete(a.pl.trust, k)
			if there && now.Tracks == len(a.pl.tracks[k]) {
				continue
			}
		}
		switch {
		case a.pl.open != k:
			delete(a.pl.tracks, k)
		case there:
			cmd = a.askPlaylist(k)
		default:
			a.pl.open = ""
		}
	}
	a.showPlaylists()
	a.showPicker()
	return cmd
}

// askPlaylist reads the tracks of a playlist, and then does something with
// them.
func (a *App) askPlaylist(key string, what ...use) tea.Cmd {
	library, id, _ := strings.Cut(key, "\x00")
	l := a.keeper(library)
	if l == nil {
		return nil
	}
	if slices.ContainsFunc(what, use.plays) {
		a.newWish()
	}
	a.pl.asked[key]++
	asked, wish := a.pl.asked[key], a.wish
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), playlistTime)
		defer cancel()
		ts, err := l.PlaylistTracks(ctx, id)
		return playlistMsg{key, asked, ts, err, what, wish}
	}
}

func (a *App) gotPlaylist(m playlistMsg) tea.Cmd {
	if m.err != nil {
		return a.say("Can't read the playlist: "+m.err.Error(), true)
	}
	if m.asked == a.pl.asked[m.key] {
		a.pl.tracks[m.key] = m.tracks
		if a.pl.open == m.key {
			a.pl.canUndo = false
			a.showPlaylists()
		}
	}
	var cmds []tea.Cmd
	for _, w := range m.what {
		if !w.plays() || m.wish == a.wish {
			cmds = append(cmds, a.use(m.tracks, w))
		}
	}
	return tea.Batch(cmds...)
}

// usePlaylist plays a playlist or adds it to the queue.
func (a *App) usePlaylist(key string, what use) tea.Cmd {
	if ts, ok := a.pl.tracks[key]; ok {
		return a.use(ts, what)
	}
	p, _ := a.playlist(key)
	return tea.Batch(a.say("Reading "+p.Name+"…", false), a.askPlaylist(key, what))
}

func (a *App) openPlaylist(p music.Playlist) tea.Cmd {
	a.pl.open, a.pl.canUndo = playlistKey(p), false
	a.filter.SetValue("")
	a.plTracks.Top()
	a.showPlaylists()
	a.plTracks.Top()
	if _, ok := a.pl.tracks[a.pl.open]; ok {
		return nil
	}
	return a.askPlaylist(a.pl.open)
}

func (a *App) closePlaylist() {
	key := a.pl.open
	a.pl.open = ""
	a.filter.SetValue("")
	a.showPlaylists()
	a.plList.Select(key)
}

// showPlaylists lists the playlists, or the tracks of the open one, that match
// the filter.
func (a *App) showPlaylists() {
	words := strings.Fields(music.Fold(a.filter.Value()))
	if a.tab != tabPlaylists {
		words = nil
	}
	var gs []treelist.Group
	if a.pl.open != "" {
		for i, t := range a.pl.tracks[a.pl.open] {
			if music.Matches(words, t.Title, t.Artist, t.Album) {
				gs = append(gs, treelist.Group{ID: fmt.Sprint(i), Data: playlistRow{t, i}})
			}
		}
		a.plTracks.SetGroups(gs)
		return
	}
	for _, name := range a.homes(a.viewNames()) {
		for _, p := range a.pl.lists[name] {
			if music.Matches(words, p.Name) {
				gs = append(gs, treelist.Group{ID: playlistKey(p), Data: p})
			}
		}
	}
	a.plList.SetGroups(gs)
}

// playlistActions are the keys that only this screen has.
func (a *App) playlistActions() [][2]string {
	if a.pl.open == "" {
		out := [][2]string{{"N", "new"}}
		if r, ok := a.plList.Current(); ok && !r.Data.(music.Playlist).ReadOnly {
			out = append(out, [2]string{"e", "rename"}, [2]string{"D", "delete"})
		}
		return out
	}
	var out [][2]string
	if p, _ := a.playlist(a.pl.open); !p.ReadOnly && a.plTracks.Len() > 0 {
		out = append(out, [2]string{"x", "remove"}, [2]string{"K", "up"}, [2]string{"J", "down"})
	}
	if a.pl.canUndo {
		out = append(out, [2]string{"u", "undo"})
	}
	return out
}

// playlistKeyPress deals with the keys that change playlists, and reports
// whether k is one.
func (a *App) playlistKeyPress(k string) (bool, tea.Cmd) {
	confirmed := a.pl.confirm
	a.pl.confirm = ""
	if a.pl.open != "" {
		return a.trackKeyPress(k, confirmed)
	}
	r, ok := a.plList.Current()
	switch k {
	case "N":
		return true, a.newPlaylist(nil)
	case "e", "D", "delete":
	default:
		return false, nil
	}
	if !ok {
		return true, nil
	}
	p := r.Data.(music.Playlist)
	if p.ReadOnly {
		return true, a.say(p.Name+" can't be changed. The server makes it, or another user owns it", false)
	}
	if k == "e" {
		return true, a.askName("New name for "+p.Name, p.Name, func(name string) tea.Cmd {
			return a.change(p.Library, p.Name+" is called "+name+" now", func(ctx context.Context, l music.Playlists) error {
				return l.RenamePlaylist(ctx, p.ID, name)
			})
		})
	}
	if confirmed != "delete "+playlistKey(p) {
		a.pl.confirm = "delete " + playlistKey(p)
		return true, a.say("Press "+k+" again to delete "+p.Name+" from "+p.Library+" for good. The music itself stays.", true)
	}
	return true, a.change(p.Library, p.Name+" is deleted", func(ctx context.Context, l music.Playlists) error { return l.DeletePlaylist(ctx, p.ID) })
}

func (a *App) trackKeyPress(k, confirmed string) (bool, tea.Cmd) {
	by := 0
	switch k {
	case "x", "delete", "u":
	case "K", "shift+up":
		by = -1
	case "J", "shift+down":
		by = 1
	default:
		return false, nil
	}
	key := a.pl.open
	p, _ := a.playlist(key)
	ts, loaded := a.pl.tracks[key]
	r, ok := a.plTracks.Current()
	switch {
	case !loaded || !ok && k != "u":
		return true, nil
	case p.ReadOnly:
		return true, a.say(p.Name+" can't be changed. The server makes it, or another user owns it", false)
	case by != 0 && a.filter.Value() != "":
		return true, a.say("Clear the filter (esc) to move tracks", false)
	}
	if gone := p.Tracks - len(ts); gone > 0 && a.pl.edits[key] == nil && !a.pl.agreed[key] {
		if confirmed != "lose "+key {
			a.pl.confirm = "lose " + key
			return true, a.say(plural(gone, "track")+" of this playlist "+isAre(gone)+" hidden, as the file is missing. A change here drops "+itThem(gone)+" for good. Press "+k+" again to go on.", true)
		}
		a.pl.agreed[key] = true
	}
	var now []music.Track
	at := 0
	text := ""
	switch {
	case k == "u":
		if !a.pl.canUndo {
			return true, nil
		}
		now, at = a.pl.undo, a.plTracks.Cursor()
		a.pl.canUndo = false
	case by != 0:
		at = r.Data.(playlistRow).at
		to := at + by
		if to < 0 || to >= len(ts) {
			return true, nil
		}
		now = slices.Clone(ts)
		now[at], now[to] = now[to], now[at]
		at = to
	default:
		at = r.Data.(playlistRow).at
		now = slices.Delete(slices.Clone(ts), at, at+1)
		text = r.Data.(playlistRow).Title + " is removed; u puts it back"
	}
	if k != "u" {
		a.pl.undo, a.pl.canUndo = ts, true
	}
	cursor := a.plTracks.Cursor()
	cmd := a.changeTracks(key, p, now)
	a.showPlaylists()
	if by != 0 || k == "u" {
		a.plTracks.Select(fmt.Sprint(at))
	} else if rows := a.plTracks.Rows(); len(rows) > 0 {
		a.plTracks.Select(rows[min(cursor, len(rows)-1)].ID)
	}
	if text != "" {
		cmd = tea.Batch(cmd, a.say(text, false))
	}
	return true, cmd
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func itThem(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func ids(ts []music.Track) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}

// unique leaves out what comes again, such as a track that was marked in the
// folder and on the server.
func unique(ids []string) []string {
	seen := map[string]bool{}
	return slices.DeleteFunc(ids, func(id string) bool {
		again := seen[id]
		seen[id] = true
		return again
	})
}

// changeTracks changes the tracks of a playlist here at once, and on the
// server after a moment without another change.
func (a *App) changeTracks(key string, p music.Playlist, now []music.Track) tea.Cmd {
	e := a.pl.edits[key]
	if e == nil {
		was := a.pl.tracks[key]
		e = &playlistEdit{was: ids(was), gone: max(p.Tracks-len(was), 0)}
		a.pl.edits[key] = e
	}
	a.pl.tracks[key] = now
	a.pl.asked[key]++ // what is on its way is out of date
	e.seq++
	e.more = e.saving
	seq := e.seq
	return tea.Tick(keepAfter, func(time.Time) tea.Msg { return savePlaylistMsg{key, seq} })
}

func (a *App) savePlaylist(key string) tea.Cmd {
	e := a.pl.edits[key]
	if e == nil || e.saving {
		return nil
	}
	library, id, _ := strings.Cut(key, "\x00")
	l := a.keeper(library)
	if l == nil {
		delete(a.pl.edits, key)
		return nil
	}
	e.saving, e.more = true, false
	was, now, gone := e.was, ids(a.pl.tracks[key]), e.gone
	return func() tea.Msg {
		if slices.Equal(was, now) {
			return savedPlaylistMsg{key, now, nil}
		}
		ctx, cancel := context.WithTimeout(context.Background(), playlistTime)
		defer cancel()
		return savedPlaylistMsg{key, now, l.ReplacePlaylist(ctx, id, was, now, gone)}
	}
}

func (a *App) savedPlaylist(m savedPlaylistMsg) tea.Cmd {
	e := a.pl.edits[m.key]
	if e == nil {
		return nil
	}
	library, _, _ := strings.Cut(m.key, "\x00")
	e.saving = false
	if m.err == nil && e.more { // changed again meanwhile
		e.was, e.gone = m.now, 0
		return a.savePlaylist(m.key)
	}
	delete(a.pl.edits, m.key)
	a.pl.canUndo = a.pl.canUndo && m.err == nil
	cmds := []tea.Cmd{a.loadPlaylists(library)}
	if m.err != nil { // show what the server has
		p, _ := a.playlist(m.key)
		cmds = append(cmds, a.say("The change to "+p.Name+" wasn't saved: "+m.err.Error(), true), a.askPlaylist(m.key))
	} else {
		a.pl.trust[m.key] = true
		delete(a.pl.agreed, m.key)
		for i, p := range a.pl.lists[library] {
			if playlistKey(p) == m.key {
				a.pl.lists[library][i].Tracks = len(m.now)
			}
		}
	}
	if a.quitting && a.pl.saved() {
		return a.leave()
	}
	return tea.Batch(cmds...)
}

// quit ends idelia, after changes to playlists are saved.
func (a *App) quit() tea.Cmd {
	if a.quitting || a.pl.saved() {
		return a.leave()
	}
	a.quitting = true
	cmds := []tea.Cmd{a.say("Saving the playlist… (press again to quit at once)", false), tea.Tick(quitTime, func(time.Time) tea.Msg { return quitMsg{} })}
	for k := range a.pl.edits {
		cmds = append(cmds, a.savePlaylist(k))
	}
	return tea.Batch(cmds...)
}

// change does something else with the playlists of a library.
func (a *App) change(library, text string, do func(context.Context, music.Playlists) error) tea.Cmd {
	l := a.keeper(library)
	if l == nil {
		return a.say(library+" is gone", true)
	}
	a.pl.changing++
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), playlistTime)
		defer cancel()
		return playlistDoneMsg{library, text, do(ctx, l), nil}
	}
}

// allThereError means that a playlist has all tracks that were to be added.
type allThereError struct {
	name  string
	count int
	wish  string // picking the same again adds them anyway
}

func (e allThereError) Error() string {
	if e.count == 1 {
		return "That track is already in " + e.name + ". To add it again, choose " + e.name + " once more"
	}
	return fmt.Sprintf("All %d tracks are already in %s. To add them again, choose %s once more", e.count, e.name, e.name)
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

// changeWith reads the IDs of what was picked, and then does something with
// them. do returns what to tell the user.
func (a *App) changeWith(pk *picker, do func(context.Context, music.Playlists, []string) (string, error)) tea.Cmd {
	l := a.keeper(pk.library)
	if l == nil {
		return a.say(pk.library+" is gone", true)
	}
	reads := map[string]func(context.Context) ([]music.Track, error){}
	for _, x := range pk.from {
		reads[markKey(x)] = a.onServer(l, x)
	}
	note := ""
	if left := len(pk.items) - len(pk.from); left > 0 {
		note = fmt.Sprintf("; %d only in a folder %s left out and still marked", left, isAre(left))
	}
	a.pl.changing++
	return tea.Batch(a.say("Adding "+pk.what+"…", false), func() tea.Msg {
		ts, err := gather(pk.from, func(ctx context.Context, x any) ([]music.Track, error) { return reads[markKey(x)](ctx) })
		text := ""
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), playlistTime)
			defer cancel()
			text, err = do(ctx, l, unique(ids(ts)))
		}
		return playlistDoneMsg{pk.library, text + note, err, pk.from}
	})
}

func (a *App) playlistDone(m playlistDoneMsg) tea.Cmd {
	a.pl.changing--
	var all allThereError
	there := errors.As(m.err, &all)
	a.pl.again = all.wish
	if m.err == nil {
		a.marks.remove(m.items...)
	}
	if a.quitting && a.pl.saved() {
		return a.leave()
	}
	say := a.say(m.text, false)
	switch {
	case there:
		say = a.say(all.Error(), false)
	case m.err != nil:
		say = a.say("That didn't work: "+m.err.Error(), true)
	}
	return tea.Batch(say, a.loadPlaylists(m.library))
}

// Adding to a playlist.

// picker asks for the playlist that tracks are added to.
type picker struct {
	library string
	what    string // is added, such as a title
	items   []any
	from    []any // of the items, those the library has
	list    treelist.Model
}

// addToPlaylist asks which playlist gets what is marked or under the cursor.
func (a *App) addToPlaylist() tea.Cmd {
	items := a.chosen()
	if len(items) == 0 {
		return a.say("Only albums and tracks can be added to a playlist", false)
	}
	pk := &picker{items: items}
	for _, sh := range a.shelves { // the server that has most of it
		l := a.keeper(sh.name())
		if l == nil || a.home(sh) != sh {
			continue
		}
		var from []any
		for _, x := range items {
			if a.onServer(l, x) != nil {
				from = append(from, x)
			}
		}
		if len(from) > len(pk.from) {
			pk.library, pk.from = sh.name(), from
		}
	}
	if len(pk.from) == 0 {
		return a.say("This music is only in a folder on this computer. A playlist can only have music from the server.", false)
	}
	pk.what = describe(pk.from)
	if len(items) == 1 {
		switch x := items[0].(type) {
		case music.Album:
			pk.what = x.Title
		case music.Track:
			pk.what = x.Title
		}
	}
	pk.list = treelist.New(func(r treelist.Row, w int) string {
		p, ok := r.Data.(music.Playlist)
		if !ok {
			return col(" + New playlist", w)
		}
		return " " + tint(r, a.theme.Fg, col(p.Name, w-1-2-13-1)) + "  " + tint(r, a.theme.Muted, rcol(plural(p.Tracks, "track"), 13)) + " "
	})
	pk.list.Flat = true
	a.picker = pk
	a.showPicker()
	return a.loadPlaylists(pk.library)
}

func (a *App) showPicker() {
	if a.picker == nil {
		return
	}
	gs := []treelist.Group{{ID: "new"}}
	for _, p := range a.pl.lists[a.picker.library] {
		if !p.ReadOnly {
			gs = append(gs, treelist.Group{ID: playlistKey(p), Data: p})
		}
	}
	a.picker.list.SetGroups(gs)
}

func (a *App) pickerKey(k string) tea.Cmd {
	pk := a.picker
	switch k {
	case "esc", "q", "left", "h":
		a.picker = nil
	case "up", "k":
		pk.list.Up()
	case "down", "j":
		pk.list.Down()
	case "pgup":
		pk.list.PageUp()
	case "pgdown":
		pk.list.PageDown()
	case "home", "g":
		pk.list.Top()
	case "end", "G":
		pk.list.Bottom()
	case "enter":
		r, ok := pk.list.Current()
		if !ok {
			return nil
		}
		a.picker = nil
		p, ok := r.Data.(music.Playlist)
		if !ok {
			return a.newPlaylist(pk)
		}
		if a.pl.edits[playlistKey(p)] != nil {
			return a.say(p.Name+" is still being saved. Try again in a moment", false)
		}
		wish := playlistKey(p)
		for _, x := range pk.from {
			wish += "\x00" + markKey(x)
		}
		anyway := a.pl.again == wish
		return a.changeWith(pk, func(ctx context.Context, l music.Playlists, ts []string) (string, error) {
			if anyway {
				return "Added " + pk.what + " to " + p.Name + " again", l.AddToPlaylist(ctx, p.ID, ts)
			}
			old, err := l.PlaylistTracks(ctx, p.ID)
			if err != nil {
				return "", err
			}
			has := map[string]bool{}
			for _, t := range old {
				has[t.ID] = true
			}
			all := len(ts)
			ts = slices.DeleteFunc(ts, func(id string) bool { return has[id] })
			switch there := all - len(ts); {
			case all > 0 && len(ts) == 0:
				return "", allThereError{p.Name, all, wish}
			case there > 0:
				return fmt.Sprintf("Added %s to %s; %d %s already in it", plural(len(ts), "track"), p.Name, there, wasWere(there)), l.AddToPlaylist(ctx, p.ID, ts)
			}
			return "Added " + pk.what + " to " + p.Name, l.AddToPlaylist(ctx, p.ID, ts)
		})
	}
	return nil
}

// newPlaylist asks for a name and makes a playlist, with what was picked if pk
// isn't nil.
func (a *App) newPlaylist(pk *picker) tea.Cmd {
	library := ""
	if pk != nil {
		library = pk.library
	} else {
		for _, name := range a.homes(a.viewNames()) {
			if a.keeper(name) != nil {
				library = name
				break
			}
		}
	}
	if library == "" {
		return a.say("Playlists need a server", false)
	}
	return a.askName("Name of the new playlist on "+library, "", func(name string) tea.Cmd {
		text := name + " is on " + library + " now"
		if pk != nil {
			return a.changeWith(pk, func(ctx context.Context, l music.Playlists, ts []string) (string, error) {
				return text + ", with " + pk.what, l.CreatePlaylist(ctx, name, ts)
			})
		}
		return a.change(library, text, func(ctx context.Context, l music.Playlists) error { return l.CreatePlaylist(ctx, name, nil) })
	})
}

// prompt asks for a line of text.
type prompt struct {
	title string
	in    textinput.Model
	done  func(string) tea.Cmd
	label string
	empty bool // no text will do, too
	// note says what the text means, and whether it will do; it may be nil.
	note func(string) (string, bool)
}

func (a *App) askName(title, text string, done func(string) tea.Cmd) tea.Cmd {
	in := newField(200, 44, a.o.Static)
	in.SetValue(text)
	a.prompt = &prompt{title: title, in: in, done: done, label: "Name: "}
	return a.prompt.in.Focus()
}

func (a *App) promptKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		a.prompt = nil
		return nil
	case "enter":
		text := strings.TrimSpace(a.prompt.in.Value())
		if text == "" && !a.prompt.empty {
			return nil
		}
		if a.prompt.note != nil {
			if _, ok := a.prompt.note(text); !ok {
				return nil // the note says why
			}
		}
		done := a.prompt.done
		a.prompt = nil
		return done(text)
	}
	var cmd tea.Cmd
	a.prompt.in, cmd = a.prompt.in.Update(msg)
	return cmd
}

// Drawing.

// promptNote returns the lines of the note in a box w wide.
func (a *App) promptNote(w int) []string {
	if a.prompt.note == nil {
		return nil
	}
	iw, _ := panel.Inner(w, 1)
	note, _ := a.prompt.note(a.prompt.in.Value())
	return strings.Split(ansi.Wrap(note, max(iw-2, 1), ""), "\n")
}

func (a *App) promptView(w, h int) string {
	iw, _ := panel.Inner(w, h)
	a.prompt.in.SetWidth(max(min(iw-6, 60), 1))
	body := "\n " + a.fg(a.theme.Accent).Render(a.prompt.label) + a.prompt.in.View()
	if a.prompt.note != nil {
		body += "\n"
		for _, l := range a.promptNote(w) {
			body += "\n " + a.fg(a.theme.Muted).Render(l)
		}
	}
	return panel.Render(a.theme, panel.Opts{Title: a.prompt.title, Focused: true, Width: w, Height: h}, body)
}

func (a *App) pickerView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	counter := ""
	if a.pl.waiting[a.picker.library] {
		counter = "loading…"
	}
	a.picker.list.SetHeight(max(ih, 1))
	return panel.Render(a.theme, panel.Opts{Title: "Add " + a.picker.what + " to", Counter: counter, Focused: true, Thumb: thumb(&a.picker.list, 0), Width: w, Height: h}, a.picker.list.View(a.theme, iw, true))
}

func (a *App) playlistsView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	waiting, keepers := false, 0
	var failed error
	for _, name := range a.homes(a.viewNames()) {
		if a.keeper(name) != nil {
			keepers++
		}
		waiting = waiting || a.pl.waiting[name]
		if err := a.pl.failed[name]; err != nil && failed == nil {
			failed = err
		}
	}
	list, title := a.list(), "Playlists"
	var counter, body string
	if a.pl.open != "" {
		p, _ := a.playlist(a.pl.open)
		ts, loaded := a.pl.tracks[a.pl.open]
		title = p.Name
		var length time.Duration
		for _, t := range ts {
			length += t.Length
		}
		counter = plural(len(ts), "track") + ", " + clock(length)
		if list.Len() != len(ts) {
			counter = fmt.Sprintf("%d of %s", list.Len(), plural(len(ts), "track"))
		}
		if gone := p.Tracks - len(ts); gone > 0 && a.pl.edits[a.pl.open] == nil && loaded {
			counter += fmt.Sprintf(", %d hidden without a file", gone)
		}
		if p.ReadOnly {
			counter += ", read-only"
		}
		if a.pl.edits[a.pl.open] != nil {
			counter += ", saving…"
		}
		switch {
		case !loaded:
			counter = ""
			body = a.middle(iw, ih, a.theme.Muted, "Loading "+plural(p.Tracks, "track")+"…")
		case len(ts) == 0:
			body = a.middle(iw, ih, a.theme.Muted, "This playlist is empty.\n\nPress P on an album or a track to add it.")
		}
	} else {
		counter = plural(list.Len(), "playlist")
		if waiting {
			counter += ", loading…"
		}
		switch {
		case list.Len() > 0 || a.filter.Value() != "":
		case waiting:
			body = a.middle(iw, ih, a.theme.Muted, "Loading playlists…")
		case failed != nil:
			body = a.middle(iw, ih, a.theme.Error, failed.Error()+"\n\nPress r to try again.")
		case keepers == 0:
			body = a.middle(iw, ih, a.theme.Muted, "Playlists are kept on a server, and there is none here.")
		default:
			body = a.middle(iw, ih, a.theme.Muted, "There are no playlists yet. Press N for a new one.")
		}
	}
	filter := ""
	if a.typing || a.filter.Value() != "" {
		a.filter.SetWidth(max(iw-4, 1))
		filter = a.fg(a.theme.Accent).Render(" / ") + a.filter.View() + "\n"
		ih--
	}
	switch {
	case body != "":
		filter = ""
	case list.Len() == 0:
		body = a.middle(iw, ih, a.theme.Muted, "Nothing matches.")
	default:
		list.SetHeight(max(ih, 1))
		body = list.View(a.theme, iw, !a.typing && !a.covered())
	}
	return panel.Render(a.theme, panel.Opts{Title: title, Counter: counter, Focused: !a.covered(), Thumb: thumb(list, strings.Count(filter, "\n")), Width: w, Height: h}, filter+body)
}

func (a *App) playlistRow(r treelist.Row, w int) string {
	p := r.Data.(music.Playlist)
	note := ""
	if p.ReadOnly {
		note = "read-only"
	}
	where := ""
	if len(a.shelves) > 1 && len(a.pl.lists) > 1 {
		where = p.Library
	}
	return " " + tint(r, a.theme.Fg, col(p.Name, max(w-1-2-9-2-14-2-13-2-10-1, 1))) + "  " + tint(r, a.theme.Muted, col(note, 9)+"  "+col(where, 14)+"  "+
		rcol(plural(p.Tracks, "track"), 13)+"  "+rcol(clock(p.Length), 10)) + " "
}

func (a *App) playlistTrackRow(r treelist.Row, w int) string {
	t := r.Data.(playlistRow)
	mark := "  "
	if s := a.player.State(); s.Playing && s.Track.ID == t.ID && s.Track.Library == t.Library {
		mark = "▸ "
	}
	rest := max(w-2-5-2-2-2-7-1, 2)
	c := a.theme.Fg
	if mark != "  " {
		c = a.theme.Accent
	}
	return tint(r, c, mark) + tint(r, a.theme.Muted, rcol(fmt.Sprint(t.at+1), 5)) + "  " + tint(r, c, col(t.Title, rest/2)) + "  " + tint(r, a.theme.Soft, col(t.Artist+" · "+t.Album, rest-rest/2)) + "  " + tint(r, a.theme.Muted, rcol(clock(t.Length), 7)) + " "
}

func (a *App) hint() string {
	if a.prompt != nil {
		return " enter save  esc cancel"
	}
	if a.menu != nil && a.picker == nil {
		if a.menu.plain {
			return " enter choose  ↑↓ move  esc back"
		}
		return " enter do it  ↑↓ move  esc back  or press the key"
	}
	return " enter add  ↑↓ move  esc cancel"
}
