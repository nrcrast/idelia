// Package player plays a queue of tracks through mpv.
//
// mpv only ever knows the current track and the next one, which it loads
// ahead so that there is no gap. The queue itself is kept here. idelia talks
// to mpv over a connection made when it starts; mpv ends when that closes,
// however idelia ends.
package player

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// maxFailures is how many tracks in a row may fail before playing stops.
const maxFailures = 3

// restartAfter is how far into a track Previous goes back to its start.
const restartAfter = 3 * time.Second

// ErrNoMPV means mpv isn't installed.
var ErrNoMPV = errors.New("idelia needs mpv to play music: install it with your package manager, such as apt or brew")

// Options configures a Player.
type Options struct {
	// Source returns what mpv opens for a track. Required.
	Source func(music.Track) (string, error)
	// Command is the mpv program; default "mpv".
	Command string
	// Args are added to mpv's arguments, for tests.
	Args []string
}

// State is what a Player is doing.
type State struct {
	Playing  bool // a track is loaded, paused or not
	Paused   bool
	Loading  bool // waiting for the track's data
	Track    music.Track
	Index    int // of Track in the queue
	Count    int // tracks in the queue
	Position time.Duration
	Length   time.Duration
	// Notice is the last problem, for the user. NoticeID changes with each.
	Notice   string
	NoticeID int
}

// Player plays one queue. It is safe for concurrent use.
type Player struct {
	o       Options
	changed chan struct{}

	mu     sync.Mutex
	mpv    *process // nil until something plays
	closed bool
	queue  []music.Track
	state  State
	fails  int // tracks failed in a row

	// entries are the queue indexes of what mpv was given, by mpv's ID.
	// gen changes when they are given up, so late replies are ignored.
	entries map[int64]int
	gen     int
	head    int64 // the first entry in mpv's playlist
	early   int64 // an entry that started before mpv said which it is
	// ending is set once the last track is read to its end; the rest of its
	// sound still plays until mpv is idle.
	ending bool
}

// New returns a player. mpv starts when something is played.
func New(o Options) *Player {
	if o.Command == "" {
		o.Command = "mpv"
	}
	return &Player{o: o, changed: make(chan struct{}, 1)}
}

// Changed receives a value after State has changed.
func (p *Player) Changed() <-chan struct{} { return p.changed }

// State returns what the player is doing.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

func (p *Player) notify() {
	select {
	case p.changed <- struct{}{}:
	default:
	}
}

// Play replaces the queue and plays it from index start.
func (p *Player) Play(queue []music.Track, start int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if start < 0 || start >= len(queue) {
		return errors.New("nothing to play")
	}
	if p.closed {
		return errors.New("the player is closed")
	}
	if p.mpv == nil {
		m, err := startMPV(p.o.Command, p.o.Args)
		if errors.Is(err, exec.ErrNotFound) {
			return ErrNoMPV
		}
		if err != nil {
			return fmt.Errorf("mpv could not start: %w", err)
		}
		p.mpv = m
		go p.listen(m)
		m.send(nil, "observe_property", 1, "pause")
		m.send(nil, "observe_property", 2, "time-pos")
		m.send(nil, "observe_property", 3, "duration")
		m.send(nil, "observe_property", 4, "paused-for-cache")
		m.send(nil, "observe_property", 5, "idle-active")
	}
	p.queue, p.fails = slices.Clone(queue), 0
	p.load(start)
	return nil
}

// load plays queue[i] at once.
func (p *Player) load(i int) {
	defer p.notify()
	p.gen++
	p.entries, p.head, p.early, p.ending = map[int64]int{}, 0, 0, false
	for ; i < len(p.queue); i++ {
		p.show(i)
		src, err := p.o.Source(p.queue[i])
		if err == nil {
			p.give(i, src, "replace")
			p.mpv.send(nil, "set_property", "pause", false)
			return
		}
		if p.failed(i, err.Error()) {
			break
		}
	}
	p.stop()
}

// show makes queue[i] the current track.
func (p *Player) show(i int) {
	t := p.queue[i]
	p.state.Playing, p.state.Loading, p.state.Paused = true, true, false
	p.state.Track, p.state.Index, p.state.Count = t, i, len(p.queue)
	p.state.Position, p.state.Length = 0, t.Length
}

// give hands queue[i] to mpv.
func (p *Player) give(i int, src, how string) {
	gen := p.gen
	p.mpv.send(func(r message) {
		if gen != p.gen || r.Data.Entry == 0 {
			return
		}
		p.entries[r.Data.Entry] = i
		if how == "replace" {
			p.head = r.Data.Entry
		}
		if p.early == r.Data.Entry {
			p.started(p.early)
		}
	}, "loadfile", src, how)
}

// started is called when mpv goes to another entry: by itself at the end of
// a track, or after load.
func (p *Player) started(entry int64) {
	i, ok := p.entries[entry]
	if !ok {
		p.early = entry
		return
	}
	p.early = 0
	if p.head != 0 && entry != p.head {
		p.mpv.send(nil, "playlist-remove", 0)
	}
	p.head = entry
	paused := p.state.Paused
	p.show(i)
	p.state.Paused = paused
	for next := i + 1; next < len(p.queue); next++ {
		src, err := p.o.Source(p.queue[next])
		if err == nil {
			p.give(next, src, "append-play")
			return
		}
		p.notice(next, err.Error())
	}
}

// ended is called when mpv is done with an entry.
func (p *Player) ended(m message) {
	i, ok := p.entries[m.Entry]
	if !ok {
		return
	}
	last := i == len(p.queue)-1
	switch m.Reason {
	case "error":
		why := m.FileError
		if why == "" {
			why = "unknown error"
		}
		if p.failed(i, why) || last {
			p.stop()
		}
	case "eof":
		p.ending = last
	}
}

// failed notes that queue[i] can't be played, and reports whether to stop
// trying.
func (p *Player) failed(i int, why string) bool {
	p.fails++
	if p.fails >= maxFailures {
		p.say(fmt.Sprintf("Stopped: %d tracks in a row can't be played, the last one %q (%s)", p.fails, p.queue[i].Title, music.Printable(why)))
		return true
	}
	p.notice(i, why)
	return false
}

func (p *Player) notice(i int, why string) {
	p.say(fmt.Sprintf("Can't play %q: %s", p.queue[i].Title, music.Printable(why)))
}

func (p *Player) say(text string) {
	p.state.Notice = text
	p.state.NoticeID++
}

// stop ends playing.
func (p *Player) stop() {
	p.gen++
	p.entries, p.head, p.early, p.ending = nil, 0, 0, false
	p.state = State{Notice: p.state.Notice, NoticeID: p.state.NoticeID}
	if p.mpv != nil {
		p.mpv.send(nil, "stop")
	}
}

// TogglePause pauses or goes on.
func (p *Player) TogglePause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mpv == nil || !p.state.Playing {
		return
	}
	p.state.Paused = !p.state.Paused
	p.mpv.send(nil, "set_property", "pause", p.state.Paused)
	p.notify()
}

// Next plays the next track; after the last one, playing stops.
func (p *Player) Next() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mpv == nil || !p.state.Playing {
		return
	}
	p.fails = 0
	if p.state.Index+1 < len(p.queue) {
		p.load(p.state.Index + 1)
		return
	}
	p.stop()
	p.notify()
}

// Previous goes back to the start of the track, or near its start to the
// track before.
func (p *Player) Previous() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mpv == nil || !p.state.Playing {
		return
	}
	p.fails = 0
	i := p.state.Index
	if p.state.Position < restartAfter && i > 0 {
		i--
	}
	p.load(i)
}

// Close ends mpv, and the music with it.
func (p *Player) Close() {
	p.mu.Lock()
	m := p.mpv
	p.mpv, p.closed = nil, true
	p.mu.Unlock()
	if m != nil {
		m.close()
	}
}

// listen follows what mpv says until it ends.
func (p *Player) listen(m *process) {
	heard := false
	for msg := range m.messages() {
		heard = true
		p.mu.Lock()
		if p.mpv == m && p.handle(m, msg) {
			p.notify()
		}
		p.mu.Unlock()
	}
	m.close()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mpv != m {
		return // closed on purpose
	}
	p.mpv = nil
	p.stop()
	if heard {
		p.say("mpv stopped unexpectedly")
	} else {
		p.say("mpv could not start; it may be too old for idelia")
	}
	p.notify()
}

// handle deals with one message, and reports whether State changed.
func (p *Player) handle(m *process, msg message) bool {
	switch msg.Event {
	case "":
		if f := m.reply(msg); f != nil {
			f(msg)
			return true
		}
	case "start-file":
		p.started(msg.Entry)
		return true
	case "end-file":
		p.ended(msg)
		return true
	case "playback-restart":
		p.state.Loading, p.fails = false, 0
		return true
	case "property-change":
		return p.property(msg)
	}
	return false
}

func (p *Player) property(msg message) bool {
	if !p.state.Playing {
		return false
	}
	switch msg.Name {
	case "idle-active":
		if !p.ending || msg.Data.Bool == nil || !*msg.Data.Bool {
			return false
		}
		p.stop()
	case "pause":
		if msg.Data.Bool == nil || p.state.Paused == *msg.Data.Bool {
			return false
		}
		p.state.Paused = *msg.Data.Bool
	case "paused-for-cache":
		if msg.Data.Bool == nil || p.state.Loading == *msg.Data.Bool {
			return false
		}
		p.state.Loading = *msg.Data.Bool
	case "duration":
		if msg.Data.Number == nil || *msg.Data.Number <= 0 {
			return false
		}
		p.state.Length = seconds(*msg.Data.Number)
	case "time-pos":
		if msg.Data.Number == nil {
			return false
		}
		was := p.state.Position
		p.state.Position = max(seconds(*msg.Data.Number), 0)
		return was.Truncate(time.Second) != p.state.Position.Truncate(time.Second)
	}
	return true
}

func seconds(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
