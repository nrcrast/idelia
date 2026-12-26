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

// MaxVolume is the loudest volume, at which the music is unchanged.
const MaxVolume = 100

// Options configures a Player.
type Options struct {
	// Source returns what mpv opens for a track. Required.
	Source func(music.Track) (string, error)
	// Report is told when a track starts, and again when it counts as
	// played. It may take its time.
	Report func(t music.Track, played bool) error
	// Command is the mpv program; default "mpv".
	Command string
	// Args are added to mpv's arguments, for tests.
	Args []string
}

// State is what a Player is doing.
type State struct {
	Playing  bool // a track is loaded, paused or not
	Paused   bool
	Loading  bool        // waiting for the track's data
	Track    music.Track // the current one, if Playing
	Index    int         // in the queue, of the current track or the one to go on with
	Count    int         // tracks in the queue
	Position time.Duration
	Length   time.Duration
	Volume   int
	// Notice is the last problem, for the user. NoticeID changes with each.
	Notice   string
	NoticeID int
	// Edit changes when what Saved returns has changed.
	Edit int
}

// Saved is what a player keeps between starts.
type Saved struct {
	Queue  []music.Track `json:"queue"`
	Index  int           `json:"index"`
	Volume int           `json:"volume"`
}

// item is a track in the queue. The same track can be there twice.
type item struct{ music.Track }

// Player plays one queue. It is safe for concurrent use.
type Player struct {
	o       Options
	changed chan struct{}
	reports chan report
	done    chan struct{} // closed when all reports are out

	mu     sync.Mutex
	mpv    *process // nil until something plays
	closed bool
	queue  []*item
	cur    *item // the current track, or the one to go on with; nil if none
	state  State // Track, Index and Count are filled in by State
	fails  int   // tracks failed in a row
	meter  meter
	told   bool // Report knows that the current track plays

	// entries are the items mpv was given, by mpv's ID. gen changes when
	// they are given up, so late replies are ignored.
	entries map[int64]*item
	gen     int
	early   int64 // an entry that started before mpv said which it is
	// ending is set once the last track is read to its end; the rest of its
	// sound still plays until mpv is idle.
	ending bool
}

type report struct {
	track  music.Track
	played bool
}

// New returns a player with what an earlier one saved. It doesn't play until
// told to, and starts mpv only then.
func New(o Options, from Saved) *Player {
	if o.Command == "" {
		o.Command = "mpv"
	}
	p := &Player{o: o, changed: make(chan struct{}, 1), reports: make(chan report, 100), done: make(chan struct{})}
	p.queue = items(from.Queue)
	if from.Index >= 0 && from.Index < len(p.queue) {
		p.cur = p.queue[from.Index]
	}
	p.state.Volume = min(max(from.Volume, 0), MaxVolume)
	go p.report()
	return p
}

func items(ts []music.Track) []*item {
	out := make([]*item, len(ts))
	for i, t := range ts {
		out[i] = &item{t}
	}
	return out
}

// report passes on what is played, in order.
func (p *Player) report() {
	defer close(p.done)
	for r := range p.reports {
		if p.o.Report == nil {
			continue
		}
		err := p.o.Report(r.track, r.played)
		for try := 1; err != nil && r.played && try < 3; try++ {
			time.Sleep(time.Duration(try) * 500 * time.Millisecond)
			err = p.o.Report(r.track, r.played)
		}
		if err != nil && r.played {
			p.mu.Lock()
			p.say(fmt.Sprintf("%q couldn't be counted as played: %s", r.track.Title, music.Printable(err.Error())))
			p.notify()
			p.mu.Unlock()
		}
	}
}

func (p *Player) tell(t music.Track, played bool) {
	if p.closed {
		return
	}
	select {
	case p.reports <- report{t, played}:
	default: // far behind; dropping one is better than stopping the music
	}
}

// Changed receives a value after State has changed.
func (p *Player) Changed() <-chan struct{} { return p.changed }

// State returns what the player is doing.
func (p *Player) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state
	s.Index, s.Count = max(p.index(p.cur), 0), len(p.queue)
	if s.Playing {
		s.Track = p.cur.Track
	}
	return s
}

// Queue returns the tracks in the queue.
func (p *Player) Queue() []music.Track {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tracks()
}

func (p *Player) tracks() []music.Track {
	ts := make([]music.Track, len(p.queue))
	for i, it := range p.queue {
		ts[i] = it.Track
	}
	return ts
}

// Saved returns what to keep for the next start.
func (p *Player) Saved() Saved {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Saved{p.tracks(), max(p.index(p.cur), 0), p.state.Volume}
}

// index returns where an item is in the queue, or -1.
func (p *Player) index(it *item) int { return slices.Index(p.queue, it) }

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
	if err := p.start(); err != nil {
		return err
	}
	p.queue, p.fails = items(queue), 0
	p.load(start)
	return nil
}

// Jump plays the track at index i of the queue.
func (p *Player) Jump(i int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if i < 0 || i >= len(p.queue) {
		return errors.New("nothing to play")
	}
	if err := p.start(); err != nil {
		return err
	}
	p.fails = 0
	p.load(i)
	return nil
}

// start starts mpv unless it runs.
func (p *Player) start() error {
	if p.closed {
		return errors.New("the player is closed")
	}
	if p.mpv != nil {
		return nil
	}
	m, err := startMPV(p.o.Command, p.o.Args)
	if errors.Is(err, exec.ErrNotFound) {
		return ErrNoMPV
	}
	if err != nil {
		return fmt.Errorf("mpv could not start: %w", err)
	}
	p.mpv = m
	go p.listen(m)
	m.send(nil, "set_property", "volume", p.state.Volume)
	for i, name := range []string{"pause", "time-pos", "duration", "paused-for-cache", "idle-active"} {
		m.send(nil, "observe_property", i+1, name)
	}
	return nil
}

// Add puts tracks at the end of the queue, or after the current one.
func (p *Player) Add(ts []music.Track, next bool) {
	p.edit(func() {
		at := len(p.queue)
		if next && p.cur != nil {
			at = p.index(p.cur) + 1
			if !p.state.Playing {
				at-- // it would be next
			}
		}
		added := items(ts)
		p.queue = slices.Insert(p.queue, at, added...)
		if len(added) > 0 && !p.state.Playing && (next || p.cur == nil) {
			p.cur = p.queue[at]
		}
	})
}

// Move moves the track at index i by some places, and returns its new index.
func (p *Player) Move(i, by int) int {
	to := i
	p.edit(func() {
		if i < 0 || i >= len(p.queue) {
			return
		}
		it := p.queue[i]
		p.queue = slices.Delete(p.queue, i, i+1)
		to = min(max(i+by, 0), len(p.queue))
		p.queue = slices.Insert(p.queue, to, it)
	})
	return to
}

// Remove takes the track at index i out of the queue. If it is playing, the
// next one plays.
func (p *Player) Remove(i int) {
	p.edit(func() {
		if i < 0 || i >= len(p.queue) {
			return
		}
		current := p.queue[i] == p.cur
		p.queue = slices.Delete(p.queue, i, i+1)
		if !current {
			return
		}
		switch playing := p.state.Playing; {
		case playing && i < len(p.queue):
			p.load(i)
		case playing:
			p.end()
		case len(p.queue) == 0:
			p.cur = nil
		default:
			p.cur = p.queue[min(i, len(p.queue)-1)]
		}
	})
}

// Clear empties the queue, which ends the music.
func (p *Player) Clear() {
	p.edit(func() {
		p.queue = nil
		p.end()
	})
}

// edit changes the queue, and tells mpv if another track is next now.
func (p *Player) edit(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next, gen := p.after(p.cur), p.gen
	change()
	p.state.Edit++
	if p.state.Playing && gen == p.gen && p.after(p.cur) != next {
		p.prepare()
	}
	p.notify()
}

// after returns the item that follows it in the queue, or nil.
func (p *Player) after(it *item) *item {
	if i := p.index(it); i >= 0 && i+1 < len(p.queue) {
		return p.queue[i+1]
	}
	return nil
}

// load plays queue[i] at once, or the first one after it that has a source.
func (p *Player) load(i int) {
	defer p.notify()
	p.gen++
	p.entries, p.early, p.ending = map[int64]*item{}, 0, false
	for ; i < len(p.queue); i++ {
		p.show(p.queue[i])
		src, err := p.o.Source(p.cur.Track)
		if err == nil {
			p.give(p.cur, src, "replace")
			p.state.Paused = false
			p.mpv.send(nil, "set_property", "pause", false)
			return
		}
		if p.failed(p.cur, err.Error()) {
			p.stop()
			return
		}
	}
	p.end()
}

// show makes it the current track.
func (p *Player) show(it *item) {
	p.cur = it
	p.state.Playing, p.state.Loading = true, true
	p.state.Position, p.state.Length = 0, it.Length
	p.state.Edit++
	p.meter, p.told = meter{}, false
}

// give hands an item to mpv.
func (p *Player) give(it *item, src, how string) {
	gen := p.gen
	p.mpv.send(func(r message) {
		if gen != p.gen || r.Data.Entry == 0 {
			return
		}
		p.entries[r.Data.Entry] = it
		if p.early == r.Data.Entry {
			p.started(p.early)
		}
	}, "loadfile", src, how)
}

// started is called when mpv goes to another entry: by itself at the end of
// a track, or after load.
func (p *Player) started(entry int64) {
	it, ok := p.entries[entry]
	if !ok {
		p.early = entry
		return
	}
	p.early, p.ending = 0, false
	if p.index(it) < 0 {
		// Taken out of the queue just as it started.
		if next := p.after(p.cur); next != nil {
			p.load(p.index(next))
		} else {
			p.end()
		}
		return
	}
	p.show(it)
	p.prepare()
}

// prepare makes mpv's list the current track and the one after it. Clearing
// keeps whatever mpv is playing, so this is safe even when mpv goes to the
// next track at the same moment.
func (p *Player) prepare() {
	p.mpv.send(nil, "playlist-clear")
	for next := p.after(p.cur); next != nil; next = p.after(next) {
		src, err := p.o.Source(next.Track)
		if err == nil {
			p.give(next, src, "append-play")
			return
		}
		p.notice(next, err.Error())
	}
}

// ended is called when mpv is done with an entry.
func (p *Player) ended(m message) {
	it, ok := p.entries[m.Entry]
	if !ok || it != p.cur {
		return
	}
	last := p.after(it) == nil
	switch m.Reason {
	case "error":
		why := m.FileError
		if why == "" {
			why = "unknown error"
		}
		if p.failed(it, why) {
			p.stop()
		} else if last {
			p.end()
		}
	case "eof":
		p.ending = last
	}
}

// failed notes that a track can't be played, and reports whether to stop
// trying.
func (p *Player) failed(it *item, why string) bool {
	p.fails++
	if p.fails >= maxFailures {
		p.say(fmt.Sprintf("Stopped: %d tracks in a row can't be played, the last one %q (%s)", p.fails, it.Title, music.Printable(why)))
		return true
	}
	p.notice(it, why)
	return false
}

func (p *Player) notice(it *item, why string) {
	p.say(fmt.Sprintf("Can't play %q: %s", it.Title, music.Printable(why)))
}

func (p *Player) say(text string) {
	p.state.Notice = text
	p.state.NoticeID++
}

// stop ends playing. The queue stays, and goes on with the current track.
func (p *Player) stop() {
	p.gen++
	p.entries, p.early, p.ending = nil, 0, false
	s := &p.state
	s.Playing, s.Paused, s.Loading, s.Position, s.Length = false, false, false, 0, 0
	s.Edit++
	if p.mpv != nil {
		p.mpv.send(nil, "stop")
	}
}

// end stops after the last track. The queue would play from its start.
func (p *Player) end() {
	p.stop()
	p.cur = nil
	if len(p.queue) > 0 {
		p.cur = p.queue[0]
	}
}

// TogglePause pauses or goes on. When stopped, it plays the queue.
func (p *Player) TogglePause() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing {
		if len(p.queue) == 0 {
			return nil
		}
		if err := p.start(); err != nil {
			return err
		}
		p.fails = 0
		p.load(max(p.index(p.cur), 0))
		return nil
	}
	p.state.Paused = !p.state.Paused
	p.mpv.send(nil, "set_property", "pause", p.state.Paused)
	p.notify()
	return nil
}

// Next plays the next track; after the last one, playing stops.
func (p *Player) Next() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing {
		return
	}
	p.fails = 0
	if next := p.after(p.cur); next != nil {
		p.load(p.index(next))
		return
	}
	p.end()
	p.notify()
}

// Previous goes back to the start of the track, or near its start to the
// track before.
func (p *Player) Previous() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing {
		return
	}
	p.fails = 0
	i := p.index(p.cur)
	if p.state.Position < restartAfter && i > 0 {
		i--
	}
	p.load(i)
}

// Seek goes forward, or back.
func (p *Player) Seek(by time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing || p.state.Loading {
		return
	}
	p.meter.jump()
	p.mpv.send(nil, "seek", by.Seconds(), "relative")
	p.notify()
}

// ChangeVolume makes the music louder, or quieter.
func (p *Player) ChangeVolume(by int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state.Volume = min(max(p.state.Volume+by, 0), MaxVolume)
	p.state.Edit++
	if p.mpv != nil {
		p.mpv.send(nil, "set_property", "volume", p.state.Volume)
	}
	p.notify()
}

// Close ends mpv, and the music with it. Reports on their way get a moment.
func (p *Player) Close() {
	p.mu.Lock()
	m := p.mpv
	first := !p.closed
	p.mpv, p.closed = nil, true
	if first {
		close(p.reports)
	}
	p.mu.Unlock()
	if m != nil {
		m.close()
	}
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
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
		if p.state.Playing && !p.told {
			p.told = true
			p.tell(p.cur.Track, false)
		}
		return true
	case "seek":
		p.meter.jump()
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
		if next := p.after(p.cur); next != nil { // added at the last moment
			p.load(p.index(next))
		} else {
			p.end()
		}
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
		if !p.state.Loading && p.meter.at(p.state.Position, p.state.Length) {
			p.tell(p.cur.Track, true)
		}
		return was.Truncate(time.Second) != p.state.Position.Truncate(time.Second)
	}
	return true
}

func seconds(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
