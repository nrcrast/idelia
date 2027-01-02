package ui

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui/panel"
	"github.com/nrcrast/idelia/internal/ui/treelist"
)

const (
	listsTime = 3 * time.Minute // for all services together
	listsAge  = 6 * time.Hour   // until the lists are made again; the services are asked once a day
	outFor    = 14              // days that a wish is on Home after its release
)

// Question is what suggestions is looked for with.
type Question struct {
	Config    config.Config
	Albums    []music.Album
	Whole     bool // Albums has those of all libraries
	Servers   []suggest.Server
	Reactions suggest.Reactions
	Again     bool // ask the services now
}

// discovery is the state of suggestions.
type discovery struct {
	lists  suggest.Lists
	made   time.Time // zero before the first
	busy   bool
	again  bool // something changed while busy, or while albums were read
	err    error
	owned  suggest.Owned
	before *suggest.Reactions // the last one; nil if there is nothing to undo
}

type (
	listsMsg struct {
		lists suggest.Lists
		err   error
	}
	linkMsg struct {
		site       string
		what, link string
		err        error
	}
)

// newRow is something new to the user.
type newRow struct {
	part, id            string
	artist, title, note string
	wish                suggest.Wish
	release             string // its ID, for a new release
	because             []suggest.Reason
	about               [][2]string  // more to tell
	track               *music.Track // where it is, if it is there
	owned               bool
}

func (a *App) canDiscover() bool {
	return a.o.Shared != nil || a.o.Discover != nil && a.o.Config.ListenBrainz != ""
}

// discover makes the lists of suggestions, in the background.
func (a *App) discover(again bool) tea.Cmd {
	if !a.canDiscover() {
		return nil
	}
	if a.disc.busy {
		a.disc.again = true
		return nil
	}
	q := Question{Config: a.o.Config, Whole: true, Reactions: a.o.Reactions, Again: again}
	for _, sh := range a.mixed() {
		if sh.loading {
			a.disc.again = true // when it is done
			return nil
		}
		q.Whole = q.Whole && sh.err == nil
		q.Albums = append(q.Albums, sh.albums...)
		if s, ok := sh.lib.(suggest.Server); ok {
			q.Servers = append(q.Servers, s)
		}
	}
	a.disc.busy, a.disc.again, a.disc.err = true, false, nil
	ask := a.o.Discover
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), listsTime)
		defer cancel()
		l, err := ask(ctx, q)
		return listsMsg{l, err}
	}
}

// discoverLater makes the lists for the first time, or when they are old.
func (a *App) discoverLater() tea.Cmd {
	if a.disc.busy || !a.disc.again && time.Since(a.disc.made) < listsAge {
		return nil
	}
	return a.discover(false)
}

// settled follows up when albums were read: with wishes that came true, and
// the lists of suggestions.
func (a *App) settled() tea.Cmd {
	for _, sh := range a.mixed() {
		if sh.loading || sh.err != nil {
			return a.discoverLater() // from what is known
		}
	}
	return tea.Batch(a.granted(), a.discoverLater(), a.look())
}

func (a *App) gotLists(m listsMsg) tea.Cmd {
	a.disc.busy = false
	a.disc.made = time.Now()
	if a.disc.err = m.err; m.err == nil {
		a.disc.lists = m.lists
	} else {
		a.disc.made = a.disc.made.Add(time.Hour - listsAge) // sooner again
	}
	a.showNew()
	a.showHome()
	if a.disc.again {
		a.disc.again = false
		return a.discover(false)
	}
	cmd := a.look()
	if a.tab == tabSuggestions && m.err == nil && m.lists.Note != "" {
		cmd = tea.Batch(cmd, a.say(m.lists.Note, true))
	}
	return cmd
}

// newRows returns everything new, by part.
func (a *App) newRows() []newRow {
	var out []newRow
	l, r := a.disc.lists, a.o.Reactions
	like := func(rs []suggest.Reason) string {
		var names []string
		for _, x := range rs {
			names = append(names, x.Name)
		}
		return "like " + strings.Join(names, ", ")
	}
	far := a.howFar()
	add := func(x newRow) {
		x.wish.Artist = x.artist
		on := false
		if slices.ContainsFunc(r.Wishes, func(w suggest.Wish) bool { return same(w, x.wish) }) && x.part != partWishes {
			x.note, on = "wishlist · "+x.note, true
		}
		out = append(out, far.on(x, on))
	}
	for _, t := range l.Week {
		if r.Hides(t.Artist) {
			continue
		}
		x := newRow{part: partWeek, id: "week " + t.ID, artist: t.Artist, title: t.Title, note: like(t.Because), because: t.Because,
			wish: suggest.Wish{Title: t.Title, Album: t.Album, Qobuz: t.Qobuz}}
		if t.Album != "" {
			on := t.Album
			if t.Year > 0 {
				on += fmt.Sprintf(" (%d)", t.Year)
			}
			x.about = append(x.about, [2]string{"Album", on})
		}
		if at, ok := a.looked.found[t.ID]; ok {
			x.track = &at
			x.note = "to try, in " + at.Library + " · " + x.note
			if !a.isApart(at.Library) {
				x.note = "in your library"
			}
		} else if a.disc.owned.Album(t.Artist, t.Album) {
			x.note, x.owned = "in your library now", true
		}
		add(x)
	}
	now := a.now()
	for _, p := range []struct {
		part string
		rs   []suggest.Release
	}{{partLiked, l.Fresh.Liked}, {partSimilar, l.Fresh.Similar}, {partReissues, l.Fresh.Reissues}} {
		for _, y := range p.rs {
			if slices.Contains(r.Releases, y.ID) || r.Hides(y.Artist) || a.disc.owned.Album(y.Artist, y.Title) {
				continue
			}
			why := like(y.Because)
			if y.Plays > 0 {
				why = "played " + times(y.Plays)
			}
			x := newRow{part: p.part, id: "release " + y.ID, artist: y.Artist, title: y.Title, note: released(y.Date, now) + " · " + why, because: y.Because,
				release: y.ID, wish: suggest.Wish{Album: y.Title, Date: y.Date, Qobuz: y.Qobuz}, about: [][2]string{{"Release", y.Kind + ", " + released(y.Date, now)}}}
			if y.Plays > 0 {
				x.about = append(x.about, [2]string{"You played " + y.Artist, times(y.Plays)})
			}
			add(x)
		}
	}
	for _, y := range l.Artists {
		if r.Hides(y.Name) || a.disc.owned.Artist(y.Name) {
			continue
		}
		x := newRow{part: partArtists, id: "artist " + music.Fold(y.Name), artist: y.Name, title: strings.Join(y.Genres[:min(2, len(y.Genres))], ", "),
			note: like(y.Because), because: y.Because, wish: suggest.Wish{Qobuz: y.Qobuz}}
		if y.Listeners > 0 {
			x.about = append(x.about, [2]string{"On ListenBrainz", plural(y.Listeners, "listener")})
		}
		add(x)
	}
	for _, w := range r.Wishes {
		out = append(out, far.on(wishRow(w, now), true))
	}
	return out
}

const (
	partWeek     = "This week"
	partLiked    = "New releases · artists you like"
	partSimilar  = "New releases · similar artists"
	partReissues = "Reissues"
	partArtists  = "New artists"
	partWishes   = "Wishlist"
)

func wishRow(w suggest.Wish, now time.Time) newRow {
	x := newRow{part: partWishes, id: "wish " + w.Artist + "\x00" + w.Album + "\x00" + w.Title, artist: w.Artist, title: w.Title, wish: w}
	switch {
	case w.Title == "":
		x.title = w.Album
	case w.Album != "":
		x.note = "on " + w.Album
	}
	if x.title == "" {
		x.title = "anything"
	}
	if w.Date != "" {
		x.note = released(w.Date, now)
	}
	return x
}

// howFar is how far programs are with what is wanted.
type howFar struct{ suggest.Progress }

func (a *App) howFar() howFar {
	if a.o.Shared == nil || a.o.Shared.Fetched == nil {
		return howFar{}
	}
	return howFar{suggest.NewProgress(a.o.Shared.Fetched())}
}

// on adds it to a row, which may be about a wish. What is there needs none.
func (p howFar) on(x newRow, wish bool) newRow {
	if x.track != nil || x.owned {
		return x
	}
	f, ok := suggest.Fetched{}, false
	if x.part == partWeek {
		f, ok = p.Track(x.artist, x.title)
	}
	if !ok && wish {
		f, ok = p.Wish(x.artist, x.wish.Album)
	}
	if !ok {
		return x
	}
	says := f.Says()
	x.note = strings.TrimSuffix(says+" · "+x.note, " · ")
	if f.Why != "" {
		says += ": " + f.Why
	}
	x.about = append([][2]string{{"Fetching", says}}, x.about...)
	return x
}

func same(x, y suggest.Wish) bool {
	return music.Fold(x.Artist) == music.Fold(y.Artist) && music.Fold(x.Album) == music.Fold(y.Album) && music.Fold(x.Title) == music.Fold(y.Title)
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// released says when something came or comes out.
func released(date string, now time.Time) string {
	d, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return "no date"
	}
	if date > now.Format(time.DateOnly) {
		return "coming " + day(d, now)
	}
	return "out " + day(d, now)
}

// homeNews are the rows on Home: wishes that are out, and some of the week.
func (a *App) homeNews() []homeRow {
	now, far := a.now(), a.howFar()
	var out []homeRow
	for _, w := range a.o.Reactions.Wishes {
		if w.Date != "" && w.Date <= now.Format(time.DateOnly) && w.Date > now.AddDate(0, 0, -outFor).Format(time.DateOnly) {
			x := far.on(wishRow(w, now), true)
			out = append(out, homeRow{part: "Out now", fresh: &x, note: x.note})
		}
	}
	for _, x := range a.newRows() {
		if x.part == partWeek {
			out = append(out, homeRow{part: partWeek, fresh: &x, note: x.note})
		}
	}
	return out
}

func (a *App) showNew() {
	var gs []treelist.Group
	for _, x := range a.newRows() {
		gs = append(gs, treelist.Group{ID: x.id, Data: x, Heading: x.part})
	}
	top := a.newList.AtTop()
	a.newList.SetGroups(headOnce(gs))
	if top { // what comes first may arrive last
		a.newList.Top()
	}
}

// newKey handles the keys for suggestions. on is what is under the cursor, if
// that is suggestions.
func (a *App) newKey(k string) (bool, tea.Cmd) {
	x, on := a.under().(newRow)
	if on {
		switch k {
		case "w":
			return true, a.wishFor(x)
		case "y":
			r := a.o.Reactions
			r.Known = append(slices.Clip(r.Known), music.Fold(x.artist))
			return true, a.react(r, x.artist+" won't be suggested again, because you know them. Press u to undo")
		case "x":
			return true, a.notThis(x)
		case "i":
			a.why(x)
			return true, nil
		}
	}
	switch {
	case k == "u" && a.disc.before != nil:
		r := *a.disc.before
		cmd := a.react(r, "Taken back")
		a.disc.before = nil
		return true, cmd
	case a.tab != tabSuggestions:
	case k == "t":
		a.tune(0, a.o.Config.Suggestions)
		return true, nil
	case k == "r":
		if !a.canDiscover() {
			return true, a.askUser()
		}
		if a.o.Shared != nil {
			return true, tea.Batch(a.say("The idelia server is making new lists. This takes a minute or two", false), a.syncNow(true))
		}
		return true, tea.Batch(a.say("Asking ListenBrainz and your server. This takes up to a minute", false), a.discover(true))
	case k == "enter" && !on:
		if a.o.Discover != nil && a.o.Shared == nil && !a.disc.busy {
			return true, a.askUser()
		}
	}
	return false, nil
}

// react keeps what the user said.
func (a *App) react(r suggest.Reactions, text string) tea.Cmd {
	was := a.o.Reactions
	a.o.Reactions, a.disc.before = r, &was
	a.showNew()
	a.showHome()
	if a.o.SaveReactions != nil {
		if err := a.o.SaveReactions(r); err != nil {
			return a.say("That can't be saved: "+err.Error(), true)
		}
	}
	return tea.Batch(a.say(text, false), a.handLater(), a.syncLater())
}

// wishFor puts something on the wishlist, or takes it off.
func (a *App) wishFor(x newRow) tea.Cmd {
	r := a.o.Reactions
	what := x.artist
	if x.wish.Title != "" || x.wish.Album != "" {
		what += " – " + x.title
	}
	if i := slices.IndexFunc(r.Wishes, func(w suggest.Wish) bool {
		if x.wish.Title == "" && x.wish.Album != "" {
			w.Title = "" // a wish for a track is for its album
		}
		return same(w, x.wish)
	}); i >= 0 {
		r.Wishes = slices.Delete(slices.Clone(r.Wishes), i, i+1)
		return a.react(r, what+" is off your wishlist")
	}
	r.Wishes = append([]suggest.Wish{x.wish}, r.Wishes...)
	return a.react(r, what+" is on your wishlist")
}

// notThis is for what the user isn't interested in.
func (a *App) notThis(x newRow) tea.Cmd {
	r := a.o.Reactions
	switch {
	case x.part == partWishes:
		return a.wishFor(x)
	case x.release != "":
		r.Releases = append(slices.Clip(r.Releases), x.release)
		return a.react(r, x.title+" won't be shown again. Press u to undo")
	}
	r.No = append(slices.Clip(r.No), music.Fold(x.artist))
	return a.react(r, x.artist+" won't be suggested again. Press u to undo")
}

// granted takes wishes that came true off the list.
func (a *App) granted() tea.Cmd {
	r := a.o.Reactions
	var got []string
	r.Wishes = slices.DeleteFunc(slices.Clone(r.Wishes), func(w suggest.Wish) bool {
		has := a.disc.owned.Has(w)
		if has {
			got = append(got, w.Artist)
		}
		return has
	})
	if len(got) == 0 {
		return nil
	}
	cmd := a.react(r, "From your wishlist, in your library now: "+strings.Join(got, ", "))
	a.disc.before = nil
	return cmd
}

// Opening.

// link returns a page with the music: the artist's if it is about them, or
// else a search.
func (a *App) link(w suggest.Wish) string {
	what := w.Artist
	switch {
	case w.Album != "":
		what += " " + w.Album
	case w.Title != "":
		what += " " + w.Title
	default:
		// It may come from another device, which mustn't choose what opens here.
		if u, err := url.Parse(w.Qobuz); err == nil && u.Scheme == "https" && u.Host == "www.qobuz.com" && u.User == nil {
			return u.String()
		}
	}
	store := a.o.Config.QobuzStore
	if store == "" {
		store = "us-en"
	}
	return "https://www.qobuz.com/" + url.PathEscape(store) + "/search/albums/" + url.PathEscape(what)
}

// openNew plays it if it is in the library, or else shows it in the browser.
func (a *App) openNew(x newRow) tea.Cmd {
	if x.track != nil {
		return a.playFound(*x.track)
	}
	if x.wish.Album != "" && a.disc.owned.Album(x.wish.Artist, x.wish.Album) {
		for _, al := range a.albums {
			if music.Fold(al.Artist) == music.Fold(x.wish.Artist) && music.Fold(al.Title) == music.Fold(x.wish.Album) {
				return a.fetch(al, playIt)
			}
		}
	}
	link, open := a.link(x.wish), a.o.OpenLink
	if open == nil {
		return a.say("Open "+link, false)
	}
	what := x.artist
	return func() tea.Msg { return linkMsg{"Qobuz", what, link, open(link)} }
}

func (a *App) opened(m linkMsg) tea.Cmd {
	text := m.site + " opens in your browser: " + m.what
	if m.err != nil {
		text = "No browser opened. The page is " + m.link
	}
	if a.setup != nil {
		a.setup.say(text, m.err != nil)
		return nil
	}
	return a.say(text, m.err != nil)
}

// why shows all that is known about a suggestion.
func (a *App) why(x newRow) {
	var items []menuItem
	for _, r := range x.because {
		plays := "played " + times(r.Plays) + " in all"
		if r.Lately {
			plays = "played " + times(r.Plays) + " in the last 90 days"
		}
		items = append(items, menuItem{label: "Similar to " + r.Name, part: plays})
	}
	for _, l := range x.about {
		items = append(items, menuItem{label: l[0], part: l[1]})
	}
	items = append(items, menuItem{label: "Open", part: a.link(x.wish), run: func() tea.Cmd { return a.openNew(x) }})
	a.choose(x.artist+" · why?", items, nil)
}

// Settings.

func (a *App) askUser() tea.Cmd {
	if a.o.Discover == nil {
		return nil
	}
	cmd := a.askName("Suggestions · your ListenBrainz user name", a.o.Config.ListenBrainz, func(name string) tea.Cmd {
		c := a.o.Config
		c.ListenBrainz = name
		ok, cmd := a.save(c)
		if !ok {
			return cmd
		}
		if sv := a.o.Server; sv != nil {
			return a.tell("The idelia server asks for "+name+" now", func(ctx context.Context) error { return sv.SetUser(ctx, name) })
		}
		a.disc.lists = suggest.Lists{}
		a.showNew()
		return a.discover(false)
	})
	a.prompt.note = func(string) (string, bool) {
		return "ListenBrainz learns this name and which artists are looked up, once a day.", true
	}
	return cmd
}

// steps draws where a setting is between two ends.
func steps(from string, at int, to string) string {
	at = min(max(at, 1), 5)
	return from + " " + strings.Repeat("─", 2*(at-1)) + "●" + strings.Repeat("─", 2*(5-at)) + " " + to
}

func orMiddle(n int) int {
	if n < 1 || n > 5 {
		return 3
	}
	return n
}

// tune shows the settings of the lists. When it is left, they are made anew if
// anything differs from was.
func (a *App) tune(row int, was config.Suggestions) {
	s := a.o.Config.Suggestions
	days := s.Days
	if days < 1 || days > suggest.Horizon {
		days = 60
	}
	onOff := func(on bool) string {
		if on {
			return "yes"
		}
		return "no"
	}
	set := func(at int, change func(s *config.Suggestions, by int)) func(int) tea.Cmd {
		return func(by int) tea.Cmd {
			c := a.o.Config
			change(&c.Suggestions, by)
			ok, cmd := a.save(c)
			if ok {
				a.tune(at, was)
			}
			return cmd
		}
	}
	step := func(n, by int) int { return min(max(orMiddle(n)+by, 1), 5) }
	without := strings.Join(s.Without, ", ")
	if without == "" {
		without = "none"
	}
	items := []menuItem{
		{label: "Based on what you played", part: "‹ " + steps("lately", orMiddle(s.Taste), "in the past") + " ›", change: set(0, func(s *config.Suggestions, by int) { s.Taste = step(s.Taste, by) })},
		{label: "Artists", part: "‹ " + steps("famous", orMiddle(s.Fame), "rare") + " ›", change: set(1, func(s *config.Suggestions, by int) { s.Fame = step(s.Fame, by) })},
		{label: "Genres to leave out", part: without, run: func() tea.Cmd {
			cmd := a.askName("Genres to leave out, such as country, metal", strings.Join(s.Without, ", "), func(text string) tea.Cmd {
				c := a.o.Config
				c.Suggestions.Without = nil
				for _, g := range strings.Split(text, ",") {
					if g = strings.TrimSpace(g); g != "" {
						c.Suggestions.Without = append(c.Suggestions.Without, g)
					}
				}
				_, cmd := a.save(c)
				a.tune(2, was)
				return cmd
			})
			a.prompt.label, a.prompt.empty = "Genres: ", true
			return cmd
		}},
		{label: "New releases of the last", part: fmt.Sprintf("‹ %d days ›", days), change: set(3, func(s *config.Suggestions, by int) { s.Days = 30 + (days/30-1+by+3)%3*30 })},
		{label: "Those that are coming", part: "‹ " + onOff(!s.OnlyOut) + " ›", change: set(4, func(s *config.Suggestions, _ int) { s.OnlyOut = !s.OnlyOut })},
		{label: "By similar artists, too", part: "‹ " + onOff(!s.OnlyLiked) + " ›", change: set(5, func(s *config.Suggestions, _ int) { s.OnlyLiked = !s.OnlyLiked })},
		{label: "Singles, too", part: "‹ " + onOff(s.Singles) + " ›", change: set(6, func(s *config.Suggestions, _ int) { s.Singles = !s.Singles })},
		{label: "ListenBrainz user name", part: a.o.Config.ListenBrainz, run: a.askUser},
	}
	if a.o.Shared != nil {
		part := "these settings apply to all your devices"
		if len(s.HandOver) > 0 {
			part = "makes the lists; hand_over in this device's config has no effect"
		}
		switch {
		case a.syncing.denied:
			part = "no access; pair this device again in the settings"
		case a.syncing.failed:
			part = "can't be reached; idelia will try again"
		}
		items[len(items)-1] = menuItem{label: "idelia server", part: part}
	}
	a.choose("Suggestions · settings", items, nil)
	a.menu.leave = func() tea.Cmd {
		s := a.o.Config.Suggestions
		if fmt.Sprint(s) == fmt.Sprint(was) || !a.canDiscover() {
			return nil
		}
		if a.o.Shared != nil {
			return tea.Batch(a.say("The idelia server is making new lists…", false), a.syncNow(false))
		}
		return tea.Batch(a.say("Making new lists…", false), a.discover(false))
	}
	a.menu.list.Select(fmt.Sprint(row))
}

// Drawing.

func (a *App) newView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	counter := ""
	switch {
	case a.o.Shared != nil && a.syncing.denied: // it is said once, too, but that is soon gone
		counter = "no access to the idelia server; pair again in the settings"
	case a.o.Shared != nil && a.syncing.busy:
		counter = "asking the idelia server…"
	case a.o.Shared != nil && a.syncing.making:
		counter = "the idelia server is making new lists…"
	case a.disc.busy:
		counter = "asking ListenBrainz and your server…"
	case !a.disc.lists.Monday.IsZero():
		counter = "week of " + a.disc.lists.Monday.Format("2 January")
	}
	loading := slices.ContainsFunc(a.shelves, func(sh *shelf) bool { return sh.loading })
	var body string
	switch {
	case a.newList.Len() > 0:
		a.newList.SetHeight(max(ih, 1))
		body = a.newList.View(a.theme, iw, !a.covered())
	case a.o.Discover == nil:
		body = a.middle(iw, ih, a.theme.Muted, "Suggestions aren't available here.")
	case !a.canDiscover():
		body = a.middle(iw, ih, a.theme.Muted, "idelia can suggest music you don't have. It uses your listening history on ListenBrainz.\nIt needs your ListenBrainz user name.\n\nPress Enter to type the name. Before that, idelia sends nothing to ListenBrainz.")
	case a.disc.busy || loading || a.syncing.busy || a.syncing.making:
		body = a.middle(iw, ih, a.theme.Muted, "Looking for suggestions. The first time takes a minute or two…")
	case a.disc.err != nil && a.o.Shared != nil:
		body = a.middle(iw, ih, a.theme.Error, a.disc.err.Error()+"\n\nPress r to ask the idelia server for them.")
	case a.disc.err != nil:
		body = a.middle(iw, ih, a.theme.Error, a.disc.err.Error()+"\n\nPress r to try again, or Enter to change the user name.")
	default:
		body = a.middle(iw, ih, a.theme.Muted, "Nothing found with these settings. Press t to change them.")
	}
	return panel.Render(a.theme, panel.Opts{Title: "Suggestions", Counter: counter, Focused: !a.covered(), Thumb: thumb(&a.newList, 0), Width: w, Height: h}, body)
}

func (a *App) newRowView(r treelist.Row, w int) string { return a.newColumns(r, r.Data.(newRow), w) }

func (a *App) newColumns(r treelist.Row, x newRow, w int) string {
	title, by := x.title, x.artist
	if x.part == partArtists { // it is about them
		title, by = by, title
	}
	return a.threeColumns(r, title, by, nil, x.note, w)
}

// threeColumns is a row with a title, whom it is by with the libraries it is
// in, and a note.
func (a *App) threeColumns(r treelist.Row, title, by string, in []string, note string, w int) string {
	n := min(48, w*36/100)
	rest := max(w-1-2-2-n-1, 2)
	first := rest * 54 / 100
	second := tint(r, a.theme.Soft, col(by, rest-first))
	if len(in) > 0 {
		second = a.withPlace(r, a.theme.Soft, by, in, rest-first)
	}
	return " " + tint(r, a.theme.Fg, col(title, first)) + "  " + second + "  " + tint(r, a.theme.Muted, col(note, n)) + " "
}
