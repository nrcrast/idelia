package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/ui/panel"
)

const (
	lyricsTime = 20 * time.Second
	// scrolled is how long lyrics with times stay where the user scrolled,
	// before they follow the music again.
	scrolled = 5 * time.Second
)

// words is the state of the lyrics, which take the queue's place.
type words struct {
	on    bool
	early bool   // asked for while what the user started was still on its way
	of    string // the track they belong to
	got   *lyrics.Lyrics
	ready bool // they are here, or there are none
	err   error
	top   int       // the first row shown
	last  int       // the largest top that makes sense
	page  int       // rows that fit
	hold  time.Time // the user scrolled; follow the music again after this
	tick  int       // the last one that was asked for
	due   time.Duration
}

type (
	wordsMsg struct {
		of  string
		got *lyrics.Lyrics
		err error
	}
	wordsTickMsg struct{ tick int }
)

func trackOf(t music.Track) string { return t.Library + "\x00" + t.ID }

// lyricsShown reports whether the lyrics are on the screen.
func (a *App) lyricsShown() bool { return a.words.on && a.playArea().on }

func (a *App) toggleLyrics() {
	a.words = words{on: !a.words.on, early: a.wish != a.begun, tick: a.words.tick}
}

// tendLyrics asks for the lyrics of what plays, and sees to it that the screen
// is drawn when the next line begins. Like tendCover it is called after every
// message.
func (a *App) tendLyrics() tea.Cmd {
	l := &a.words
	if a.o.Lyrics == nil || !a.lyricsShown() {
		return nil
	}
	s := a.player.State()
	if of := trackOf(s.Track); of != l.of {
		if l.of != "" && l.ready && l.got == nil && !l.early { // there were none; back to the queue
			a.toggleLyrics()
			return nil
		}
		*l = words{on: true, early: l.early && l.of == "", of: of, tick: l.tick + 1}
		get, t := a.o.Lyrics, s.Track
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), lyricsTime)
			defer cancel()
			got, err := get(ctx, t)
			return wordsMsg{of, got, err}
		}
	}
	if l.got == nil || !l.got.Timed || !s.Playing || s.Paused || s.Loading {
		l.due = 0
		return nil
	}
	next := l.got.Now(s.Position) + 1
	if next >= len(l.got.Lines) {
		return nil
	}
	at := l.got.Lines[next].At
	if at == l.due {
		// Asked for already. The music may have been slower than expected, so
		// look again when it says where it is.
		if left := at - s.Position; left > 100*time.Millisecond {
			return nil
		}
	}
	l.due = at
	l.tick++
	tick := l.tick
	return tea.Tick(max(at-s.Position, 0)+20*time.Millisecond, func(time.Time) tea.Msg { return wordsTickMsg{tick} })
}

func (a *App) wordsMessage(msg tea.Msg) {
	l := &a.words
	switch msg := msg.(type) {
	case wordsMsg:
		if msg.of == l.of {
			l.got, l.err, l.ready = msg.got, msg.err, true
		}
	case wordsTickMsg:
		if msg.tick == l.tick {
			l.due = 0
		}
	}
}

// lyricsKey deals with the keys while the lyrics are shown. Those that change
// the queue do nothing, as it can't be seen.
func (a *App) lyricsKey(k string) (done bool) {
	l := &a.words
	to := l.top
	switch k {
	case "tab", "esc", "left", "h":
		a.toggleLyrics()
		return true
	case "up", "k":
		to--
	case "down", "j":
		to++
	case "pgup":
		to -= l.page
	case "pgdown":
		to += l.page
	case "home", "g":
		to = 0
	case "end", "G":
		to = l.last
	case "space", "n", "p", "[", "]", "-", "+", "=", "L", "T", "1", "2", "3", "4", "5", "6", "7", "s", "?", "q", "v", "f", "r":
		return false
	default:
		return true
	}
	a.scrollLyrics(to - l.top)
	return true
}

func (a *App) scrollLyrics(by int) {
	l := &a.words
	l.top, l.hold = min(max(l.top+by, 0), l.last), time.Now().Add(scrolled)
}

func (a *App) lyricsView(w, h int) string {
	iw, ih := panel.Inner(w, h)
	l := &a.words
	o := panel.Opts{Title: "Lyrics", Counter: a.player.State().Track.Title, Focused: !a.covered(), Width: w, Height: h, Footer: a.notice, FooterColor: a.theme.Fg}
	if a.isErr {
		o.FooterColor = a.theme.Error
	}
	switch {
	case !l.ready:
		return panel.Render(a.theme, o, a.middle(iw, ih, a.theme.Muted, "Looking for lyrics…"))
	case l.err != nil:
		return panel.Render(a.theme, o, a.middle(iw, ih, a.theme.Error, "The lyrics can't be read: "+l.err.Error()))
	case l.got == nil:
		return panel.Render(a.theme, o, a.middle(iw, ih, a.theme.Muted, "There are no lyrics for this track."))
	}
	now := -1
	if l.got.Timed {
		now = l.got.Now(a.player.State().Position)
	}
	var rows []string
	from := 0 // the first row of the current line
	for i, x := range l.got.Lines {
		style, mark := a.fg(a.theme.Fg), "  "
		switch {
		case !l.got.Timed:
		case i == now:
			style, mark, from = a.fg(a.theme.Accent).Bold(true), "▸ ", len(rows)
		case i < now:
			style = a.fg(a.theme.Muted)
		default:
			style = a.fg(a.theme.Soft)
		}
		for j, r := range strings.Split(ansi.Wrap(x.Text, max(iw-4, 1), ""), "\n") {
			if j > 0 {
				mark = "  "
			}
			rows = append(rows, " "+style.Render(mark+r))
		}
	}
	l.page, l.last = ih, max(len(rows)-ih, 0)
	if l.got.Timed && time.Now().After(l.hold) {
		l.top = from - ih/3
	}
	l.top = min(max(l.top, 0), l.last)
	if l.last > 0 { // the mark for the place, at least one row high
		size := max(ih*ih/len(rows), 1)
		at := l.top * (ih - size) / l.last
		o.Thumb = [2]int{at, at + size}
	}
	return panel.Render(a.theme, o, strings.Join(rows[l.top:min(l.top+ih, len(rows))], "\n"))
}
