package ui

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/player"
	"github.com/nrcrast/idelia/internal/ui/panel"
)

const (
	// besideQueue is from how many columns on what plays is beside the queue.
	besideQueue = 100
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

func (a *App) playingView(w, h int) string {
	p := a.playArea()
	if !p.on {
		return a.queueView(w, h)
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
		return lipgloss.JoinHorizontal(lipgloss.Top, panel.Render(a.theme, o, strings.Join(lines, "\n")), a.queueView(w-p.left, h))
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
	return panel.Render(a.theme, o, strings.Join(lines, "\n")) + "\n" + a.queueView(w, h-p.top)
}

// names returns five lines about the current track.
func (a *App) names(w int) []string {
	s := a.player.State()
	t := s.Track
	line := func(c lipgloss.TerminalColor, bold bool, parts ...string) string {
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

var coverNames = map[cover.Way]string{cover.Auto: "Automatic", cover.Pictures: "Real pictures", cover.Coarse: "Coarse, with coloured characters", cover.Off: "Off"}

// covers is the choice in the settings.
func (a *App) covers() cover.Way {
	w, _ := cover.Parse(a.o.Config.Covers)
	return w
}

// coverWay is how covers are drawn now.
func (a *App) coverWay() cover.Way {
	return cmp.Or(a.o.CoversHere, a.covers(), a.o.CoversBest, cover.Off)
}

func (a *App) coverNote() string {
	switch {
	case a.o.CoversHere != cover.Auto:
		return "Not used in this terminal: $IDELIA_COVERS says " + string(a.o.CoversHere) + "."
	case a.covers() == cover.Pictures && a.o.CoversBest != cover.Pictures:
		return "This terminal isn't known to show pictures. If you see odd characters, choose another way."
	case a.covers() == cover.Auto:
		return "What this terminal can do: " + map[cover.Way]string{cover.Pictures: "real pictures", cover.Coarse: "coarse ones", cover.Off: "none, it has too few colours"}[cmp.Or(a.o.CoversBest, cover.Off)] + "."
	}
	return "The cover of what plays is on the screen Playing."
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
	c, p := &a.cover, a.playArea()
	if p.w == 0 || a.o.Cover == nil {
		if !p.on && c.failed { // ask again when the screen is opened again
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
	size := image.Pt(p.w, p.h)
	if a.coverWay() != cover.Pictures || c.img == nil || c.id != 0 && c.asked == size {
		return nil
	}
	if c.id == 0 {
		// Few programs pick such numbers, and it is no small one that
		// terminals would take for one of 256 colours.
		c.id = uint32(rand.IntN(0xff0000)) + 0x10000
		id, img := c.id, c.img
		c.out.put(func() string {
			s, err := cover.Send(img, id)
			if err != nil {
				return ""
			}
			return s
		})
	}
	c.asked = size
	id := c.id
	c.out.put(func() string { return cover.Size(id, size.X, size.Y) })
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
	id := c.id
	c.id, c.asked = 0, image.Point{}
	c.out.put(func() string { return cover.Forget(id) })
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
				return cover.Text(c.id, w, h)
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
