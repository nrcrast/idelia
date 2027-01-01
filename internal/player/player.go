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
	"math/rand/v2"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// maxFailures is how many tracks in a row may fail before playing stops.
const maxFailures = 3

// restartAfter is how far into a track Previous goes back to its start.
const restartAfter = 3 * time.Second

const (
	// sourceTime is how long looking up a track's file or address may take, and
	// checkTime how long asking its library whether it works may.
	sourceTime = 10 * time.Second
	checkTime  = 8 * time.Second
	// early is how far before its end a track that stops was cut off. Lengths
	// in files aren't exact.
	early = 5 * time.Second
)

// ErrNoMPV means mpv isn't installed.
var ErrNoMPV = errors.New("idelia needs mpv to play music: install it with your package manager, such as apt or brew")

// MaxVolume is the loudest volume, at which the music is unchanged.
const MaxVolume = 100

// Repeat says what plays after the last track, or after every one.
type Repeat int

const (
	RepeatOff Repeat = iota
	RepeatAll        // the queue starts again
	RepeatOne        // the track plays again, until the user goes on
)

// Options configures a Player.
type Options struct {
	// Source returns what mpv opens for a track. Required.
	Source func(music.Track) (string, error)
	// Check is asked when a track fails: it returns why the track's library
	// can't be used, or nil if the track itself must be the problem.
	Check func(music.Track) error
	// Report is told when a track starts, and again when it counts as
	// played, with the time. It may take its time.
	Report func(t music.Track, played bool, at time.Time) error
	// Command is the mpv program; default "mpv".
	Command string
	// Deck makes the sound instead of mpv; for pages.
	Deck Deck
	// Args are added to mpv's arguments, for tests.
	Args []string
}

// State is what a Player is doing.
type State struct {
	Playing bool // a track is loaded, paused or not
	Paused  bool
	Loading bool        // waiting for the track's data
	Track   music.Track // the current one, or the one to go on with
	Index   int         // in the queue, of the current track or the one to go on with
	Count   int         // tracks in the queue
	// NextFrom and NextTo are the part of the queue that was added by hand
	// and is still to come. It plays before the rest.
	NextFrom, NextTo int
	// Position is where the track is, or would go on when not Playing.
	Position time.Duration
	Length   time.Duration
	Volume   int
	Repeat   Repeat
	Over     bool // the queue was played to its end
	// Mix says where more tracks have to come from before the queue ends.
	Mix Mix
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
	Added  []int         `json:"added,omitempty"` // those added by hand
	Volume int           `json:"volume"`
	Repeat Repeat        `json:"repeat,omitempty"`
	// Position is where the current track goes on, Counted whether it has
	// been reported as played, and Over whether the queue was played to its
	// end.
	Position      time.Duration `json:"position,omitempty"`
	Counted       bool          `json:"counted,omitempty"`
	Over          bool          `json:"over,omitempty"`
	Mix           []string      `json:"mix,omitempty"`
	music.Station               // that plays, if any
}

// item is a track in the queue. The same track can be there twice.
type item struct {
	music.Track
	mine bool // added by hand, rather than with an album that was started
}

// Player plays one queue. It is safe for concurrent use.
type Player struct {
	gain    Gain
	o       Options
	changed chan struct{}
	reports chan report
	done    chan struct{} // closed when all reports are out

	mu     sync.Mutex
	mpv    link // nil until something plays
	closed bool
	queue  []*item
	cur    *item // the current track, or the one to go on with; nil if none
	state  State // Track, Index and Count are filled in by State
	fails  int   // tracks failed in a row
	meter  meter
	told   bool // Report knows that the current track plays
	over   bool // the queue was played to its end
	// again is the last track that was cut off and tried again, and where.
	again   *item
	againAt time.Duration

	// entries are the items mpv was given, by mpv's ID. gen changes when
	// they are given up, so late replies are ignored.
	entries map[int64]*item
	gen     int
	prep    int            // changes when another track is prepared
	begun   bool           // mpv has begun with the current track
	from    time.Duration  // where the current track was told to start
	want    *time.Duration // where to go once the track is loaded
	early   int64          // an entry that started before mpv said which it is
	// ending is set once the last track is read to its end; the rest of its
	// sound still plays until mpv is idle.
	ending bool
}

type report struct {
	track  music.Track
	played bool
	at     time.Time
}

// New returns a player with what an earlier one saved. It doesn't play until
// told to, and starts mpv only then.
func New(o Options, from Saved) *Player {
	if o.Command == "" {
		o.Command = "mpv"
	}
	p := &Player{o: o, changed: make(chan struct{}, 1), reports: make(chan report, 100), done: make(chan struct{})}
	p.queue = items(from.Queue)
	for _, i := range from.Added {
		if i >= 0 && i < len(p.queue) {
			p.queue[i].mine = true
		}
	}
	if from.Index >= 0 && from.Index < len(p.queue) {
		p.cur = p.queue[from.Index]
		p.state.Position = max(from.Position, 0)
		p.meter.counted, p.over = from.Counted, from.Over
		p.state.Mix = Mix{from.Mix, from.Station}
	}
	if from.Repeat == RepeatAll || from.Repeat == RepeatOne {
		p.state.Repeat = from.Repeat
	}
	p.state.Volume = min(max(from.Volume, 0), MaxVolume)
	go p.report()
	return p
}

func items(ts []music.Track) []*item {
	out := make([]*item, len(ts))
	for i, t := range ts {
		out[i] = &item{Track: t}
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
		err := p.o.Report(r.track, r.played, r.at)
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
	case p.reports <- report{t, played, time.Now()}:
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
	s.NextFrom, s.NextTo = p.waiting()
	s.Over = p.over && !s.Playing
	if p.cur != nil {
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
	s := Saved{Queue: p.tracks(), Index: max(p.index(p.cur), 0), Volume: p.state.Volume, Repeat: p.state.Repeat,
		Position: p.state.Position, Counted: p.meter.counted, Over: p.over && !p.state.Playing, Mix: p.state.Mix.Libraries, Station: p.state.Mix.Station}
	for i, it := range p.queue {
		if it.mine {
			s.Added = append(s.Added, i)
		}
	}
	return s
}

// index returns where an item is in the queue, or -1.
func (p *Player) index(it *item) int { return slices.Index(p.queue, it) }

// waiting returns the part of the queue that was added by hand and is still
// to come. It is right after the current track, or begins with the one to go
// on with.
func (p *Player) waiting() (from, to int) {
	from = p.index(p.cur)
	if from < 0 || p.state.Playing || !p.cur.mine {
		from++
	}
	for to = from; to < len(p.queue) && p.queue[to].mine; to++ {
	}
	return from, to
}

func (p *Player) notify() {
	select {
	case p.changed <- struct{}{}:
	default:
	}
}

// Play plays tracks from index start. They replace the queue, except for what
// was added by hand and is still to come: that plays after the first track.
func (p *Player) Play(queue []music.Track, start int) error { return p.play(queue, start, Mix{}) }

// Mix is music without an end: a shuffle of whole libraries, or a station.
type Mix struct {
	Libraries     []string // none if there is no mix
	music.Station          // that plays from them, if it isn't all of them
}

// Follow makes a mix of what comes after the current track and Up next.
func (p *Player) Follow(m Mix) {
	p.edit(func() {
		_, to := p.waiting()
		p.queue, p.state.Mix = p.queue[:to:to], m
	})
}

// PlayMix is Play for the first tracks of a mix.
// Extend adds more.
func (p *Player) PlayMix(ts []music.Track, m Mix) error { return p.play(ts, 0, m) }

// Extend adds tracks to the end of the queue if a mix plays.
func (p *Player) Extend(ts []music.Track) {
	p.edit(func() {
		if len(p.state.Mix.Libraries) > 0 {
			p.queue = append(p.queue, items(ts)...)
		}
	})
}

func (p *Player) play(queue []music.Track, start int, mix Mix) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if start < 0 || start >= len(queue) {
		return errors.New("nothing to play")
	}
	if err := p.start(); err != nil {
		return err
	}
	from, to := p.waiting()
	mine := slices.Clone(p.queue[from:to])
	p.state.Mix = mix
	p.queue, p.fails = slices.Insert(items(queue), start+1, mine...), 0
	p.load(start, 0)
	return nil
}

// Jump plays the track at index i of the queue. What was added by hand still
// comes next, unless the jump is to a track among it.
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
	p.jump(i)
	return nil
}

func (p *Player) jump(i int) {
	it := p.queue[i]
	if from, to := p.waiting(); i < from || i >= to {
		mine := slices.Clone(p.queue[from:to])
		p.queue = slices.Delete(p.queue, from, to)
		p.queue = slices.Insert(p.queue, p.index(it)+1, mine...)
	}
	p.load(p.index(it), 0)
}

// start starts mpv unless it runs.
func (p *Player) start() error {
	if p.closed {
		return errors.New("the player is closed")
	}
	if p.mpv != nil {
		return nil
	}
	m, err := p.connect()
	if errors.Is(err, exec.ErrNotFound) {
		return ErrNoMPV
	}
	if err != nil {
		return fmt.Errorf("mpv could not start: %w", err)
	}
	p.mpv = m
	go p.listen(m)
	m.send(nil, "set_property", "volume", p.state.Volume)
	p.sendGain()
	for i, name := range []string{"pause", "time-pos", "duration", "paused-for-cache", "idle-active"} {
		m.send(nil, "observe_property", i+1, name)
	}
	return nil
}

// connect starts what plays.
func (p *Player) connect() (link, error) {
	if p.o.Deck != nil {
		return newStandIn(p.o.Deck), nil
	}
	m, err := startMPV(p.o.Command, p.o.Args)
	if err != nil {
		return nil, err // not m, which would be a link that isn't nil
	}
	return m, nil
}

// Add puts tracks before the rest of the queue: after those added before, or
// next of all.
func (p *Player) Add(ts []music.Track, next bool) {
	p.edit(func() {
		added := items(ts)
		for _, it := range added {
			it.mine = true
		}
		from, at := p.waiting()
		if next {
			at = from
		}
		first := false // the music would go on with it
		if !p.state.Playing && len(added) > 0 {
			first = p.cur == nil || p.over || next && p.state.Position == 0
		}
		if first {
			at = max(p.index(p.cur), 0)
		}
		p.queue = slices.Insert(p.queue, at, added...)
		if first {
			p.cur, p.over, p.state.Position = p.queue[at], false, 0
		}
	})
}

// Move moves the track at index i by some places, and returns its new index.
// Between tracks added by hand it becomes one of them, and behind the others
// it no longer is.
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
		from, _ := p.waiting()
		if it != p.cur && to >= from {
			before := to == from || p.queue[to-1].mine
			after := to+1 < len(p.queue) && p.queue[to+1].mine
			it.mine = after || it.mine && before
		}
		// Moving the current track can leave others in between.
		last := from
		for j := from; j < len(p.queue); j++ {
			if p.queue[j].mine {
				last = j
			}
		}
		for j := from; j < last; j++ {
			p.queue[j].mine = true
		}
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
		p.state.Position = 0
		switch playing := p.state.Playing; {
		case playing && i < len(p.queue):
			p.load(i, 0)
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
		p.queue, p.state.Mix = nil, Mix{}
		p.end()
	})
}

// Shuffle mixes the rest of the queue. What was added by hand stays as it is.
func (p *Player) Shuffle() {
	p.edit(func() {
		_, to := p.waiting()
		rest := p.queue[to:]
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	})
}

// ChangeRepeat goes to the next way to repeat, and returns it.
func (p *Player) ChangeRepeat() Repeat {
	p.edit(func() { p.state.Repeat = (p.state.Repeat + 1) % 3 })
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state.Repeat
}

// edit changes the queue, and tells mpv if another track is next now.
func (p *Player) edit(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next, gen := p.next(), p.gen
	change()
	p.state.Edit++
	if p.state.Playing && gen == p.gen && p.begun && p.next() != next {
		p.prepare()
	}
	p.notify()
}

// after returns the item that follows it in the queue, or nil. When all is
// repeated, the first follows the last.
func (p *Player) after(it *item) *item {
	switch i := p.index(it); {
	case i >= 0 && i+1 < len(p.queue):
		return p.queue[i+1]
	case i >= 0 && p.state.Repeat == RepeatAll:
		return p.queue[0]
	}
	return nil
}

// next returns the item that plays when the current one has ended, or nil.
func (p *Player) next() *item {
	if p.state.Repeat == RepeatOne && p.index(p.cur) >= 0 {
		return p.cur
	}
	return p.after(p.cur)
}

// forget makes everything mpv was told so far, and everything asked for it,
// a thing of the past.
func (p *Player) forget() {
	p.gen++
	p.entries, p.early, p.ending, p.begun = map[int64]*item{}, 0, false, false
}

// load plays queue[i] from a position.
func (p *Player) load(i int, at time.Duration) {
	p.forget()
	it := p.queue[i]
	p.show(it, at)
	p.mpv.send(nil, "stop")
	p.state.Paused = false
	p.mpv.send(nil, "set_property", "pause", false)
	p.find(it, func(src string, err error) {
		if err != nil {
			p.problem(it, err, at)
			return
		}
		start := "none"
		if at > 0 {
			start = fmt.Sprintf("%.3f", at.Seconds())
		}
		p.from = at
		p.mpv.send(nil, "set_property", "start", start)
		p.give(it, src, "replace")
	})
	p.notify()
}

// find looks up what mpv opens for a track.
func (p *Player) find(it *item, then func(src string, err error)) {
	t := it.Track
	p.ask(sourceTime, func() (string, error) { return p.o.Source(t) }, then)
}

// ask gets an answer that may take long, such as from a network folder that
// hangs, without holding up anything. then gets it, unless something else is
// played by then.
func (p *Player) ask(limit time.Duration, question func() (string, error), then func(string, error)) {
	type answer struct {
		text string
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		text, err := question()
		got <- answer{text, err}
	}()
	gen := p.gen
	go func() {
		var a answer
		select {
		case a = <-got:
		case <-time.After(limit):
			a.err = music.Unreachable("it didn't answer in time")
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if gen == p.gen && p.mpv != nil {
			then(a.text, a.err)
			p.notify()
		}
	}()
}

// show makes it the current track.
func (p *Player) show(it *item, at time.Duration) {
	if it != p.cur || at == 0 {
		p.meter, p.told = meter{}, false
	}
	p.meter.jump()
	p.cur, p.over, p.want = it, false, nil
	p.state.Playing, p.state.Loading = true, true
	p.state.Position, p.state.Length = at, it.Length
	p.state.Edit++
}

// give hands an item to mpv.
func (p *Player) give(it *item, src, how string) {
	gen := p.gen
	p.mpv.load(func(r message) {
		if gen != p.gen || r.Data.Entry == 0 {
			return
		}
		p.entries[r.Data.Entry] = it
		if p.early == r.Data.Entry {
			p.started(p.early)
		}
	}, it, src, how, p.gainOf(it), p.untold(it))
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
	if p.index(it) < 0 { // taken out of the queue just as it started
		p.forward()
		return
	}
	if it != p.cur || p.begun { // begun: it plays again
		p.wrapped(it)
		p.show(it, 0)
	}
	p.begun = true
	p.prepare()
}

// forward plays the track after the current one, or ends.
func (p *Player) forward() { p.goTo(p.after(p.cur)) }

func (p *Player) goTo(next *item) {
	if next == nil {
		p.end()
		return
	}
	p.wrapped(next)
	p.load(p.index(next), 0)
}

// wrapped is called before next plays. If the queue starts again with it,
// nothing in it is still to come from the user.
func (p *Player) wrapped(next *item) {
	if next == p.queue[0] && p.cur == p.queue[len(p.queue)-1] && p.state.Repeat == RepeatAll {
		for _, it := range p.queue {
			it.mine = false
		}
	}
}

// prepare makes mpv's list the current track and the one after it. Clearing
// keeps whatever mpv is playing, so this is safe even when mpv goes to the
// next track at the same moment. If the next one can't be found, that is said
// when it is its turn.
func (p *Player) prepare() {
	p.mpv.send(nil, "playlist-clear")
	p.prep++
	prep, next := p.prep, p.next()
	if next == nil {
		return
	}
	p.find(next, func(src string, err error) {
		if err == nil && prep == p.prep {
			p.give(next, src, "append-play")
		}
	})
}

// ended is called when mpv is done with an entry.
func (p *Player) ended(m message) {
	it, ok := p.entries[m.Entry]
	if !ok || it != p.cur {
		return
	}
	switch m.Reason {
	case "error":
		if strings.Contains(m.FileError, "audio output") {
			p.halt(fmt.Sprintf("Stopped at %q: the sound output failed", it.Title), p.state.Position)
			return
		}
		why := m.FileError
		if why == "" {
			why = "unknown error"
		}
		p.suspect(it, func() { p.failed(it, why) })
	case "eof":
		if !p.cutOff(it) {
			p.ending = true
			return
		}
		at := p.state.Position
		p.suspect(it, func() {
			if p.again == it && at < p.againAt+early {
				p.forward() // that is all there is of it
				return
			}
			p.again, p.againAt = it, at
			p.load(p.index(it), at)
		})
	}
}

// cutOff reports whether the current track ended long before it should. mpv
// calls it an end when a server goes away.
func (p *Player) cutOff(it *item) bool {
	length := p.state.Length
	if it.Length > 0 {
		length = min(length, it.Length)
	}
	return p.state.Position+early < length
}

// suspect asks the library of a track that failed whether it works, and stops
// if it doesn't. Otherwise it goes on with fine.
func (p *Player) suspect(it *item, fine func()) {
	at := p.state.Position
	p.forget()
	p.state.Loading = true
	p.mpv.send(nil, "stop")
	if p.o.Check == nil {
		fine()
		return
	}
	t := it.Track
	p.ask(checkTime, func() (string, error) { return "", p.o.Check(t) }, func(_ string, err error) {
		if err != nil && !p.unusable(it, err, at) || err == nil {
			fine()
		}
	})
}

// problem deals with a track whose file or address isn't there.
func (p *Player) problem(it *item, err error, at time.Duration) {
	if !p.unusable(it, err, at) {
		p.failed(it, err.Error())
	}
}

// unusable stops if err means that a track's library can't be used, and
// reports whether it does. Trying the next track wouldn't help.
func (p *Player) unusable(it *item, err error, at time.Duration) bool {
	why := music.Printable(err.Error())
	switch {
	case errors.Is(err, music.ErrUnreachable):
		p.halt(fmt.Sprintf("Stopped at %q: %s can't be reached (%s)", it.Title, it.Library, why), at)
	case errors.Is(err, music.ErrRefused):
		p.halt(fmt.Sprintf("Stopped at %q: %s; add %s again in the settings", it.Title, why, it.Library), at)
	default:
		return false
	}
	return true
}

// failed skips a track that can't be played, or stops after too many.
func (p *Player) failed(it *item, why string) {
	why = music.Printable(why)
	p.fails++
	if p.fails >= maxFailures {
		p.halt(fmt.Sprintf("Stopped: %d tracks in a row can't be played, the last one %q (%s)", p.fails, it.Title, why), 0)
		return
	}
	p.say(fmt.Sprintf("Can't play %q: %s", it.Title, why))
	p.forward()
}

func (p *Player) say(text string) {
	p.state.Notice = text
	p.state.NoticeID++
}

// halt stops because of a problem. Playing again goes on from at.
func (p *Player) halt(text string, at time.Duration) {
	p.stop()
	p.state.Position = at
	p.say(text)
}

// stop ends playing. The queue stays, and goes on with the current track.
func (p *Player) stop() {
	p.forget()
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
	p.cur, p.over = nil, true
	for _, it := range p.queue {
		it.mine = false // they have been played
	}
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
		p.load(max(p.index(p.cur), 0), p.state.Position)
		return nil
	}
	p.state.Paused = !p.state.Paused
	p.state.Edit++ // the position is worth keeping now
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
	p.forward()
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
	if p.state.Position >= restartAfter || i == 0 {
		p.load(i, 0)
	} else if p.cur.mine { // it stays next
		p.load(i-1, 0)
	} else {
		p.jump(i - 1)
	}
}

// Seek goes forward, or back.
func (p *Player) Seek(by time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing {
		return
	}
	if p.state.Loading {
		p.wantAt(p.state.Position + by)
		return
	}
	p.meter.jump()
	p.mpv.send(nil, "seek", by.Seconds(), "relative")
	p.notify()
}

// wantAt keeps a place to go to once the track is loaded, as mpv can't until
// then.
func (p *Player) wantAt(at time.Duration) {
	at = max(at, 0)
	p.want, p.state.Position = &at, at
	p.notify()
}

// SeekTo goes to a place in the track.
func (p *Player) SeekTo(at time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state.Playing {
		return
	}
	if p.state.Loading {
		p.wantAt(at)
		return
	}
	p.meter.jump()
	p.mpv.send(nil, "seek", max(at, 0).Seconds(), "absolute")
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
func (p *Player) listen(m link) {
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
	at := p.state.Position
	p.stop()
	p.state.Position = at
	if heard {
		p.say("mpv stopped unexpectedly")
	} else {
		p.say("mpv could not start; it may be too old for idelia")
	}
	p.notify()
}

// handle deals with one message, and reports whether State changed.
func (p *Player) handle(m link, msg message) bool {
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
		if !p.begun {
			return false
		}
		p.state.Loading = false
		if p.from > 0 { // the next track starts at its beginning
			p.from = 0
			p.mpv.send(nil, "set_property", "start", "none")
		}
		if p.want != nil {
			p.meter.jump()
			p.mpv.send(nil, "seek", p.want.Seconds(), "absolute")
			p.want = nil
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
	if !p.state.Playing || !p.begun && msg.Name != "pause" {
		return false // about an earlier track
	}
	switch msg.Name {
	case "idle-active":
		if !p.ending || msg.Data.Bool == nil || !*msg.Data.Bool {
			return false
		}
		p.goTo(p.next()) // there is one if it was added at the last moment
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
		if p.want != nil {
			return false // it goes elsewhere in a moment
		}
		was := p.state.Position
		p.state.Position = max(seconds(*msg.Data.Number), 0)
		if p.state.Loading {
			return true
		}
		counts := p.meter.at(p.state.Position, p.state.Length)
		if p.meter.heard > 0 { // only now is there sound, as far as mpv can tell
			p.fails = 0
			if !p.told {
				p.told = true
				p.tell(p.cur.Track, false)
			}
		}
		if counts {
			p.tell(p.cur.Track, true)
		}
		return was.Truncate(time.Second) != p.state.Position.Truncate(time.Second)
	}
	return true
}

func seconds(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
