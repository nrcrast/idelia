package player

import (
	"iter"
	"math"
	"strconv"
	"sync"
	"time"
)

const (
	// wholeUpTo is the longest track that is decoded beforehand: it takes
	// about 20 MB a minute.
	wholeUpTo = 10 * time.Minute
	// patience is how long nothing may come from a server, as for mpv.
	patience = 15 * time.Second
	tickEach = 100 * time.Millisecond
	// near is how far a start that was planned may be off before it is moved,
	// and tooLate how short before it that is no longer done.
	near    = 0.03
	tooLate = 0.2
	// lead is how far ahead a decoded track is told to start, as a start in
	// the past would come late by an unknown time.
	lead = 0.02
)

// standIn takes mpv's place in a page. It understands the commands idelia
// gives mpv and says what mpv would, and has a Deck make the sound.
//
// Everything happens in one goroutine, in order, so that neither the player
// nor the browser ever waits.
type standIn struct {
	deck Deck

	mu      sync.Mutex
	wake    *sync.Cond
	todo    []func()
	said    []message
	closed  bool
	request int
	replies map[int]func(message)

	// What follows belongs to the goroutine.
	last          int64
	list          []*entry // the current one and those after it
	paused        bool
	from          float64 // where the next track that is loaded starts
	boost, untold float64 // decibels: for all, and for tracks without values
	since         time.Time
	waits         bool
}

// entry is a track that idelia gave.
type entry struct {
	id     int64
	it     *item
	src    string
	mode   string // of ReplayGain: "track", "album" or "no"
	sound  Sound
	whole  bool
	ready  bool
	failed string
	length float64
	begun  bool // it is current, and plays or is paused
	set    bool // it has a time to start
	at     float64
	from   float64
}

func newStandIn(d Deck) *standIn {
	s := &standIn{deck: d, replies: map[int]func(message){}}
	s.wake = sync.NewCond(&s.mu)
	go s.work()
	go func() {
		for s.do(s.tick) {
			time.Sleep(tickEach)
		}
	}()
	return s
}

// do has the goroutine do something, and reports whether it still will.
func (s *standIn) do(f func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.todo = append(s.todo, f)
	s.wake.Broadcast()
	return true
}

func (s *standIn) work() {
	for {
		s.mu.Lock()
		for len(s.todo) == 0 && !s.closed {
			s.wake.Wait()
		}
		if len(s.todo) == 0 {
			s.mu.Unlock()
			s.drop(0)
			return
		}
		f := s.todo[0]
		s.todo = s.todo[1:]
		s.mu.Unlock()
		f()
	}
}

func (s *standIn) say(m message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.said = append(s.said, m)
	s.wake.Broadcast()
}

func (s *standIn) tell(name string, is any) {
	m := message{Event: "property-change", Name: name}
	switch is := is.(type) {
	case bool:
		m.Data.Bool = &is
	case float64:
		m.Data.Number = &is
	}
	s.say(m)
}

func (s *standIn) messages() iter.Seq[message] {
	return func(yield func(message) bool) {
		for {
			s.mu.Lock()
			for len(s.said) == 0 && !s.closed {
				s.wake.Wait()
			}
			if s.closed {
				s.mu.Unlock()
				return
			}
			m := s.said[0]
			s.said = s.said[1:]
			s.mu.Unlock()
			if !yield(m) {
				return
			}
		}
	}
}

func (s *standIn) reply(m message) func(message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.replies[m.RequestID]
	delete(s.replies, m.RequestID)
	return f
}

func (s *standIn) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.wake.Broadcast()
}

// expect keeps what to do with an answer, and returns the request's number.
func (s *standIn) expect(reply func(message)) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.request++
	if reply != nil {
		s.replies[s.request] = reply
	}
	return s.request
}

func (s *standIn) load(reply func(message), it *item, src, how, gain string) {
	request := s.expect(reply)
	s.do(func() {
		s.last++
		e := &entry{id: s.last, it: it, src: src, mode: gain}
		s.say(message{RequestID: request, Data: payload{Entry: e.id}})
		if how == "replace" {
			s.drop(0)
			e.from = s.from
		}
		s.list = append(s.list, e)
		s.open(e, len(s.list) > 1 && s.fits(e))
		if len(s.list) == 1 {
			s.turn()
		}
	})
}

// fits reports whether a track can be decoded beforehand.
func (s *standIn) fits(e *entry) bool {
	return s.deck.Exact() && e.it.Length > 0 && e.it.Length <= wholeUpTo
}

func (s *standIn) send(reply func(message), command ...any) {
	request := s.expect(reply)
	s.do(func() {
		answer := message{RequestID: request}
		switch command[0] {
		case "get_property": // only the path is asked for
			if cur := s.current(); cur != nil {
				answer.Data.Text = cur.src
			}
		case "stop":
			s.drop(0)
			s.tell("idle-active", true)
		case "playlist-clear":
			s.drop(1)
		case "seek":
			to := command[1].(float64)
			if cur := s.current(); cur != nil && cur.begun {
				if command[2] == "relative" {
					to += s.position(cur)
				}
				s.seek(cur, max(to, 0))
			}
		case "set_property":
			s.set(command[1].(string), command[2])
		}
		if reply != nil {
			s.say(answer)
		}
	})
}

func (s *standIn) set(name string, to any) {
	switch name {
	case "pause":
		s.pause(to.(bool))
	case "volume":
		s.deck.Volume(math.Pow(float64(to.(int))/MaxVolume, 3)) // as mpv does
	case "start":
		s.from, _ = strconv.ParseFloat(to.(string), 64) // "none" is 0
	case "replaygain-preamp":
		s.boost = float64(to.(int))
		s.level()
	case "replaygain-fallback":
		s.untold = float64(to.(int))
		s.level()
	case "replaygain":
		if cur := s.current(); cur != nil {
			cur.mode = to.(string)
		}
		s.level()
	}
}

func (s *standIn) pause(on bool) {
	s.paused, s.since = on, time.Now()
	s.deck.Pause(on)
	s.tell("pause", on)
	if !on {
		s.plan()
	}
}

func (s *standIn) current() *entry {
	if len(s.list) == 0 {
		return nil
	}
	return s.list[0]
}

// drop forgets the tracks from index i of the list on.
func (s *standIn) drop(i int) {
	for _, e := range s.list[min(i, len(s.list)):] {
		e.sound.Close()
	}
	s.list = s.list[:min(i, len(s.list))]
}

func (s *standIn) open(e *entry, whole bool) {
	e.whole, e.ready, e.set = whole, false, false
	var sound Sound
	sound = s.deck.Open(e.src, whole, func(x SoundEvent) {
		s.do(func() {
			if e.sound == sound {
				for _, have := range s.list {
					if have == e {
						s.event(e, x)
						return
					}
				}
			}
		})
	})
	e.sound = sound
	sound.Gain(s.gain(e))
}

func (s *standIn) event(e *entry, x SoundEvent) {
	cur := e == s.current()
	if cur {
		s.since = time.Now()
	}
	switch x.Kind {
	case SoundReady:
		e.ready, e.length = true, x.Length
		if e.length <= 0 {
			e.length = e.it.Length.Seconds()
		}
		if cur && !e.begun {
			s.begin(e)
		}
		s.plan()
	case SoundWaits, SoundGoesOn:
		if cur && e.begun {
			s.waits = x.Kind == SoundWaits
			s.tell("paused-for-cache", s.waits)
			s.plan()
		}
	case SoundEnded:
		if cur && e.begun {
			s.over(e)
		}
	case SoundBlocked:
		if cur {
			s.pause(true)
		}
	case SoundFailed:
		if e.whole { // perhaps the browser can play it all the same
			e.sound.Close()
			s.open(e, false)
			return
		}
		e.failed = x.Why
		if cur {
			s.fail(e)
		}
	}
}

// turn makes the first of the list the current track.
func (s *standIn) turn() {
	e := s.current()
	if e == nil {
		s.tell("idle-active", true)
		return
	}
	s.since, s.waits = time.Now(), false
	s.tell("idle-active", false)
	s.say(message{Event: "start-file", Entry: e.id})
	switch {
	case e.failed != "":
		s.fail(e)
	case e.set: // it plays already
		e.begun = true
		s.playing(e)
	case e.ready:
		s.begin(e)
	}
}

func (s *standIn) fail(e *entry) {
	s.drop(0)
	s.say(message{Event: "end-file", Entry: e.id, Reason: "error", FileError: e.failed})
}

func (s *standIn) begin(e *entry) {
	e.begun = true
	s.start(e, s.soon(e), e.from)
	s.playing(e)
}

// soon is the earliest time at which a track can start.
func (s *standIn) soon(e *entry) float64 {
	if e.whole {
		return s.deck.Now() + lead
	}
	return s.deck.Now()
}

func (s *standIn) start(e *entry, at, from float64) {
	e.set, e.at, e.from = true, at, from
	e.sound.Start(at, from)
}

func (s *standIn) playing(e *entry) {
	s.tell("duration", e.length)
	s.say(message{Event: "playback-restart"})
	s.tell("time-pos", s.position(e))
}

func (s *standIn) position(e *entry) float64 {
	if e.whole {
		return min(max(e.from+s.deck.Now()-e.at, 0), e.length)
	}
	return e.sound.Position()
}

func (s *standIn) seek(e *entry, to float64) {
	s.say(message{Event: "seek"})
	if to >= e.length && e.length > 0 {
		s.tell("time-pos", e.length)
		s.leave(e)
		return
	}
	s.hold()
	s.start(e, s.soon(e), to)
	s.playing(e)
	s.plan()
}

// over is called when a track was played to its end.
func (s *standIn) over(e *entry) {
	s.tell("time-pos", s.position(e))
	s.leave(e)
}

// leave goes on with the next track.
func (s *standIn) leave(e *entry) {
	s.say(message{Event: "end-file", Entry: e.id, Reason: "eof"})
	e.sound.Close()
	s.list = s.list[1:]
	if next := s.current(); next != nil && next.set && next.at > s.deck.Now()+tooLate {
		s.start(next, s.soon(next), 0) // the end came sooner than planned
	}
	s.turn()
	s.plan()
}

// plan has the next track start exactly when the current one ends, if both
// allow it.
func (s *standIn) plan() {
	if len(s.list) < 2 {
		return
	}
	cur, next := s.list[0], s.list[1]
	if !cur.begun || !next.ready || !next.whole {
		return
	}
	if s.waits || s.paused && !cur.whole { // nobody knows when it will end
		s.hold()
		return
	}
	now := s.deck.Now()
	end := now + cur.length - s.position(cur)
	if cur.whole {
		end = cur.at + cur.length - cur.from
	}
	if next.set && (math.Abs(next.at-end) < near || next.at-now < tooLate) {
		return
	}
	s.start(next, max(end, s.soon(next)), 0)
}

// hold takes the start of the next track back.
func (s *standIn) hold() {
	if len(s.list) > 1 && s.list[1].set {
		s.list[1].set = false
		s.list[1].sound.Hold()
	}
}

func (s *standIn) tick() {
	cur := s.current()
	if cur == nil || s.paused && cur.begun {
		return
	}
	if (!cur.begun || s.waits) && time.Since(s.since) > patience {
		cur.failed = "nothing came for too long"
		s.fail(cur)
		return
	}
	if !cur.begun || s.waits {
		return
	}
	if len(s.list) > 1 && s.list[1].set && s.deck.Now() >= s.list[1].at {
		s.tell("time-pos", cur.length)
		s.leave(cur)
		return
	}
	s.tell("time-pos", s.position(cur))
	s.plan()
}

// level tells the deck how loud the tracks are.
func (s *standIn) level() {
	for _, e := range s.list {
		e.sound.Gain(s.gain(e))
	}
}

// gain returns how loud a track is played, as mpv would.
func (s *standIn) gain(e *entry) float64 {
	g := e.it.TrackGain
	if e.mode == "album" && e.it.AlbumGain != nil || g == nil {
		g = e.it.AlbumGain
	}
	if e.mode == "no" {
		return 1
	}
	if g == nil {
		return math.Pow(10, s.untold/20)
	}
	v := math.Pow(10, (g.DB+s.boost)/20)
	if g.Peak > 0 {
		v = min(v, 1/g.Peak) // or it would clip
	}
	return v
}
