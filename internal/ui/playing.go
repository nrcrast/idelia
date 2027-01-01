package ui

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/ui/panel"
)

const (
	// besideQueue is from how many columns on what plays is beside the queue.
	besideQueue = 100
	// withColumn is from how many columns on it is beside the other lists.
	withColumn = 160
	// coverPause is how long to wait for another track before asking for a
	// cover.
	coverPause = 150 * time.Millisecond
	coverTime  = 20 * time.Second
)

// playArea says how the screen "Playing" is divided.
type playArea struct {
	on   bool // off when it isn't shown, or has nothing to show
	all  int  // the height between the header and the last rows
	top  int  // the height of what plays, if it is above the queue
	left int  // its width, if it is beside it
	w, h int  // of the cover, in characters; 0 for none
}

func (a *App) playArea() playArea {
	if a.tab != tabQueue || a.setup != nil || a.settings != nil || a.help || a.h < 16 || a.queueList.Len() == 0 {
		return playArea{}
	}
	covers := a.coverWay() != cover.Off
	if a.w < besideQueue {
		p := playArea{on: true, all: a.h - 2, top: 7}
		if covers {
			p.w, p.h = 10, 5
		}
		return p
	}
	p := playArea{on: true, all: a.h - 3}
	const names = 6 // rows below the cover, with an empty one
	most := min(p.all-2-names, (a.w*45/100-4)/2, cover.MaxCells/2)
	if !covers || most < 5 {
		p.left = 40
		return p
	}
	p.w, p.h = 2*most, most
	p.left = max(p.w+4, 40)
	return p
}

// column says how what plays is shown at the side of the other screens.
type column struct {
	on   bool
	wide int
	w, h int // of the cover
}

func (a *App) column() column {
	if a.w < withColumn || a.h < 24 || a.tab == tabQueue && a.settings == nil && !a.help && a.setup == nil || a.queueList.Len() == 0 {
		return column{}
	}
	c := column{on: true, wide: min(max(a.w*27/100, 44), 64)}
	if a.coverWay() != cover.Off {
		const below = 6 + 5 // names, and what is next
		c.h = min((c.wide-4)/2, a.h-3-2-below)
		c.w = 2 * c.h
	}
	return c
}

func (a *App) columnView(c column, h int) string {
	s := a.player.State()
	iw, ih := panel.Inner(c.wide, h)
	o := panel.Opts{Title: "Playing", Width: c.wide, Height: h}
	switch {
	case !s.Playing:
		o.Title = "Nothing playing"
	case s.Paused:
		o.Title = "Paused"
	case s.Loading:
		o.Title = "Loading"
	}
	if !s.Playing || len(s.Mix.Libraries) == 0 {
		o.Counter = fmt.Sprintf("%d of %d", s.Index+1, s.Count)
	}
	var lines []string
	if c.h > 0 {
		margin := strings.Repeat(" ", (iw-c.w)/2)
		for _, l := range strings.Split(a.coverText(c.w, c.h), "\n") {
			lines = append(lines, margin+l)
		}
	}
	lines = append(lines, "")
	for _, l := range a.names(iw - 2) {
		lines = append(lines, " "+l)
	}
	if rows := a.queueList.Rows(); s.Index+1 < len(rows) && len(lines)+3 <= ih {
		lines = append(lines, "", a.fg(a.theme.Accent).Bold(true).Render(" Next"))
		for _, r := range rows[s.Index+1 : min(len(rows), s.Index+1+ih-len(lines))] {
			t := r.Data.(music.Track)
			title := ansi.Truncate(t.Title, iw-2, "…")
			line := " " + a.fg(a.theme.Fg).Render(title)
			if left := iw - 2 - lipgloss.Width(title) - 2; left > 5 && t.Artist != s.Track.Artist {
				line += "  " + a.fg(a.theme.Muted).Render(ansi.Truncate(t.Artist, left, "…"))
			}
			lines = append(lines, line)
		}
	}
	return panel.Render(a.theme, o, strings.Join(lines, "\n"))
}

// progressRow is the place in the track across the whole window, with room for
// a message if it has no other place.
func (a *App) progressRow(message bool) string {
	if !message || a.notice == "" {
		return " " + a.progress(a.w-2)
	}
	text := ansi.Truncate(a.notice, a.w*2/3, "…")
	c := a.theme.Fg
	if a.isErr {
		c = a.theme.Error
	}
	return " " + a.progress(a.w-2-3-lipgloss.Width(text)) + "   " + a.fg(c).Render(text)
}

// coverSize is how large the cover is on the screen now, in characters.
func (a *App) coverSize() (w, h int) {
	if p := a.playArea(); p.on {
		return p.w, p.h
	}
	c := a.column()
	return c.w, c.h
}

func (a *App) playingView(w, h int) string {
	p := a.playArea()
	if !p.on {
		return a.queueView(w, h)
	}
	right := a.queueView
	if a.words.on {
		right = a.lyricsView
	}
	s := a.player.State()
	o := panel.Opts{Title: "Playing", Counter: fmt.Sprintf("%d of %d", s.Index+1, s.Count)}
	switch {
	case !s.Playing:
		o.Title = "Nothing playing"
		o.Counter = ""
	case s.Paused:
		o.Title = "Paused"
	case s.Loading:
		o.Title = "Loading"
	}
	if s.Playing && len(s.Mix.Libraries) > 0 {
		o.Counter = ""
	}
	if p.left > 0 {
		o.Width, o.Height = p.left, h
		var lines []string
		if p.h > 0 {
			margin := strings.Repeat(" ", (p.left-2-p.w)/2)
			for _, l := range strings.Split(a.coverText(p.w, p.h), "\n") {
				lines = append(lines, margin+l)
			}
		}
		lines = append(append(lines, ""), a.names(p.left-4)...)
		for i := p.h; i < len(lines); i++ {
			lines[i] = " " + lines[i]
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, panel.Render(a.theme, o, strings.Join(lines, "\n")), right(w-p.left, h))
	}
	o.Width, o.Height = w, p.top
	left := make([]string, p.top-2)
	room := w - 4
	if p.w > 0 {
		left = strings.Split(a.coverText(p.w, p.h), "\n")
		room -= p.w + 2
	}
	lines := append(a.names(room)[:4], a.progress(room))
	for i := range lines {
		if lines[i] = " " + lines[i]; p.w > 0 {
			lines[i] = " " + left[i] + " " + lines[i]
		}
	}
	return panel.Render(a.theme, o, strings.Join(lines, "\n")) + "\n" + right(w, h-p.top)
}

// names returns five lines about the current track.
func (a *App) names(w int) []string {
	s := a.player.State()
	t := s.Track
	line := func(c color.Color, bold bool, parts ...string) string {
		parts = slices.DeleteFunc(parts, func(p string) bool { return p == "" })
		return a.fg(c).Bold(bold).Render(ansi.Truncate(strings.Join(parts, " · "), max(w, 0), "…"))
	}
	al, _ := a.trackAlbum(t)
	year, number := "", ""
	if al.Year > 0 {
		year = fmt.Sprint(al.Year)
	}
	switch {
	case t.Number == 0:
	case t.Disc > 1:
		number = fmt.Sprintf("disc %d, track %d", t.Disc, t.Number)
	case al.Tracks >= t.Number:
		number = fmt.Sprintf("track %d of %d", t.Number, al.Tracks)
	default:
		number = fmt.Sprintf("track %d", t.Number)
	}
	volume, last := "", mixName(s.Mix)
	if s.Volume != player.MaxVolume {
		volume = fmt.Sprintf("volume %d%%", s.Volume)
	}
	file := line(a.theme.Muted, false, t.Library+" "+t.Format, volume)
	if !s.Playing {
		hint := "space plays it"
		if s.Position >= time.Second {
			hint = "space goes on at " + clock(s.Position)
		}
		return []string{line(a.theme.Fg, true, t.Title), line(a.theme.Soft, false, t.Artist), line(a.theme.Muted, false, t.Album, year, number), line(a.theme.Muted, false, hint), file}
	}
	out := []string{line(a.theme.Accent, true, t.Title), line(a.theme.Soft, false, t.Artist), line(a.theme.Muted, false, t.Album, year, number), file, line(a.theme.Muted, false, last)}
	if last != "" && a.w < besideQueue { // only four fit
		out[3] = line(a.theme.Muted, false, t.Library+" "+t.Format, volume, last)
	}
	return out
}

// trackAlbum finds the album of a track among those that are known.
func (a *App) trackAlbum(t music.Track) (music.Album, bool) {
	at := music.Copy{Library: t.Library, ID: t.AlbumID}
	if al, ok := a.apart[at]; ok {
		return al, true
	}
	for _, sh := range a.shelves {
		if sh.name() != t.Library {
			continue
		}
		for _, al := range sh.albums {
			if al.ID == t.AlbumID {
				return al, true
			}
		}
	}
	return music.Album{}, false
}

// Covers.

var coverNames = map[cover.Way]string{cover.Auto: "Automatic", cover.Pictures: "Real pictures", cover.Coarse: "Coarse", cover.Off: "Off"}

// covers is the choice in the settings.
func (a *App) covers() cover.Way {
	w, _ := cover.Parse(a.o.Config.Covers)
	return w
}

// coverWay is how covers are drawn now.
func (a *App) coverWay() cover.Way {
	return cmp.Or(a.o.CoversHere, a.covers(), a.o.CoversBest, cover.Off)
}

func (a *App) shower() cover.Shower {
	if a.o.Shower == nil {
		return cover.Kitty{}
	}
	return a.o.Shower
}

func (a *App) coverNote() string {
	switch {
	case a.o.CoversHere != cover.Auto:
		return "This has no effect in this terminal: $IDELIA_COVERS says " + string(a.o.CoversHere) + "."
	case a.covers() == cover.Pictures && a.o.CoversBest != cover.Pictures:
		return "This terminal may not show pictures. If you see odd characters, choose another value."
	case a.covers() == cover.Auto:
		return map[cover.Way]string{cover.Pictures: "This terminal shows real pictures.", cover.Coarse: "This terminal shows coarse covers, made of coloured characters.", cover.Off: "This terminal shows no covers. It has too few colours."}[cmp.Or(a.o.CoversBest, cover.Off)]
	}
	return "The Playing screen shows the cover."
}

func (a *App) changeCovers(by int) tea.Cmd {
	c := a.o.Config
	c.Covers = string(cover.Ways[(slices.Index(cover.Ways, a.covers())+by)%len(cover.Ways)])
	_, cmd := a.save(c)
	return cmd
}

// covers is the state of the cover on the screen.
type covers struct {
	of     string      // whose it is
	img    image.Image // nil while it is on its way, or if there is none
	failed bool
	out    outbox

	id     uint32       // the picture that the terminal has; 0 for none
	asked  image.Point  // the size it was told last
	ready  coverSentMsg // what it can show now
	text   string       // drawn coarsely
	coarse image.Point  // in this size
}

type (
	coverDueMsg struct {
		of string
		t  music.Track
	}
	coverMsg struct {
		of  string
		img image.Image
		err error
	}
	coverSentMsg struct {
		id   uint32
		size image.Point
	}
)

// outbox writes to the terminal in the order things were put in.
type outbox struct {
	mu    sync.Mutex // held while writing
	list  sync.Mutex
	parts []func() string
}

func (o *outbox) put(f func() string) {
	o.list.Lock()
	defer o.list.Unlock()
	o.parts = append(o.parts, f)
}

// tendCover asks for the cover of what plays if it isn't there yet, and gives
// it to the terminal. It is called after every message, and mostly has
// nothing to do.
func (a *App) tendCover() tea.Cmd {
	c := &a.cover
	w, h := a.coverSize()
	if w == 0 || a.o.Cover == nil {
		if c.failed { // ask again when the screen is opened again
			c.of, c.failed = "", false
		}
		return nil
	}
	t := a.player.State().Track
	if of := t.Library + "\x00" + cmp.Or(t.AlbumID, t.ID); of != c.of {
		c.of, c.img, c.failed, c.text = of, nil, false, ""
		forget := a.forgetCover()
		return tea.Batch(forget, tea.Tick(coverPause, func(time.Time) tea.Msg { return coverDueMsg{of, t} }))
	}
	size := image.Pt(w, h)
	if a.coverWay() != cover.Pictures || c.img == nil || c.id != 0 && c.asked == size {
		return nil
	}
	if c.id == 0 {
		// Few programs pick such numbers, and it is no small one that
		// terminals would take for one of 256 colours.
		c.id = uint32(rand.IntN(0xff0000)) + 0x10000
		id, img, show := c.id, c.img, a.shower()
		c.out.put(func() string {
			s, err := show.Send(img, id)
			if err != nil {
				return ""
			}
			return s
		})
	}
	c.asked = size
	id, show := c.id, a.shower()
	c.out.put(func() string { return show.Size(id, size.X, size.Y) })
	return tea.Sequence(a.writeOut(), func() tea.Msg { return coverSentMsg{id, size} })
}

func (a *App) coverMessage(msg tea.Msg) tea.Cmd {
	c := &a.cover
	switch msg := msg.(type) {
	case coverDueMsg:
		if msg.of != c.of {
			return nil
		}
		get := a.o.Cover
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), coverTime)
			defer cancel()
			img, err := get(ctx, msg.t)
			return coverMsg{msg.of, img, err}
		}
	case coverMsg:
		if msg.of == c.of {
			c.img, c.failed = msg.img, msg.err != nil
		}
	case coverSentMsg:
		if msg.id == c.id && msg.size == c.asked {
			c.ready = msg
		}
	}
	return nil
}

// forgetCover takes the picture away from the terminal.
func (a *App) forgetCover() tea.Cmd {
	c := &a.cover
	if c.id == 0 {
		return nil
	}
	id, show := c.id, a.shower()
	c.id, c.asked = 0, image.Point{}
	c.out.put(func() string { return show.Forget(id) })
	return a.writeOut()
}

// writeOut writes what is in the outbox, each part whole, so that it doesn't
// get mixed up with the drawing of the screen.
func (a *App) writeOut() tea.Cmd {
	o, to := &a.cover.out, a.o.Terminal
	return func() tea.Msg {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.list.Lock()
		parts := o.parts
		o.parts = nil
		o.list.Unlock()
		for _, f := range parts {
			if to != nil {
				_, _ = to.Write([]byte(f()))
			}
		}
		return nil
	}
}

// coverText returns the cover, or its empty room.
func (a *App) coverText(w, h int) string {
	c, size := &a.cover, image.Pt(w, h)
	t := a.player.State().Track
	if c.img != nil && c.of == t.Library+"\x00"+cmp.Or(t.AlbumID, t.ID) {
		switch a.coverWay() {
		case cover.Pictures:
			if c.id != 0 && c.ready == (coverSentMsg{c.id, size}) {
				return a.shower().Text(c.id, w, h)
			}
		case cover.Coarse:
			if c.text == "" || c.coarse != size {
				c.text, c.coarse = cover.Blocks(c.img, w, h), size
			}
			return c.text
		}
	}
	empty := make([]string, h)
	for i := range empty {
		empty[i] = strings.Repeat(" ", w)
	}
	if c.failed && w >= 12 {
		empty[h/2] = a.fg(a.theme.Muted).Render(lipgloss.PlaceHorizontal(w, lipgloss.Center, "no cover"))
	}
	return strings.Join(empty, "\n")
}

// leave ends the program.
func (a *App) leave() tea.Cmd {
	if forget := a.forgetCover(); forget != nil {
		return tea.Sequence(forget, tea.Quit)
	}
	return tea.Quit
}
