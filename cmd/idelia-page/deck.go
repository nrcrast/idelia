//go:build js

package main

import (
	"context"
	"math"
	"syscall/js"

	"github.com/nrcrast/idelia/internal/player"
)

// deck makes the sound with the browser. Go has one thread there, so nothing
// here needs a lock.
type deck struct {
	audio  js.Value // the AudioContext
	master js.Value // the user's volume
	exact  bool     // decode tracks beforehand
	paused bool
	plays  *element // the element that was started last, if it is there
	waker  js.Func
}

func newDeck(exact bool) *deck {
	d := &deck{audio: window.Get("AudioContext").New(), exact: exact}
	d.master = d.audio.Call("createGain")
	d.master.Call("connect", d.audio.Get("destination"))
	// The browser allows sound only from a key or a click on.
	d.waker = js.FuncOf(func(js.Value, []js.Value) any {
		if !d.paused && d.audio.Get("state").String() == "suspended" {
			d.audio.Call("resume")
		}
		return nil
	})
	window.Get("idelia").Set("wake", d.waker)
	return d
}

func (d *deck) Now() float64     { return d.audio.Get("currentTime").Float() }
func (d *deck) Exact() bool      { return d.exact }
func (d *deck) Volume(v float64) { d.glide(d.master, v) }

// glide changes a volume without a click.
func (d *deck) glide(node js.Value, v float64) {
	node.Get("gain").Call("setTargetAtTime", v, d.Now(), 0.01)
}

func (d *deck) Pause(on bool) {
	if d.paused == on {
		return
	}
	d.paused = on
	if on {
		d.audio.Call("suspend")
	} else {
		d.audio.Call("resume")
	}
	if e := d.plays; e != nil {
		if on {
			e.audio.Call("pause")
		} else {
			e.play()
		}
	}
}

func (d *deck) Open(src string, whole bool, tell func(player.SoundEvent)) player.Sound {
	if whole {
		return d.decode(src, tell)
	}
	return d.element(src, tell)
}

func (d *deck) gain() js.Value {
	g := d.audio.Call("createGain")
	g.Call("connect", d.master)
	return g
}

// element is a track in an <audio> element.
type element struct {
	d       *deck
	audio   js.Value
	node    js.Value
	out     js.Value
	tell    func(player.SoundEvent)
	heard   js.Func
	blob    string // its address, if it was fetched as a whole
	cancel  context.CancelFunc
	ready   bool
	started bool
	closed  bool
}

var events = []string{"canplay", "progress", "waiting", "playing", "ended", "error"}

func (d *deck) element(src string, tell func(player.SoundEvent)) *element {
	ctx, cancel := context.WithCancel(context.Background())
	e := &element{d: d, audio: window.Get("Audio").New(), out: d.gain(), tell: tell, cancel: cancel}
	e.audio.Set("crossOrigin", "anonymous") // or the volume control would get silence
	e.audio.Set("preload", "auto")
	e.node = d.audio.Call("createMediaElementSource", e.audio)
	e.node.Call("connect", e.out)
	e.heard = js.FuncOf(func(_ js.Value, args []js.Value) any { e.event(args[0].Get("type").String()); return nil })
	for _, name := range events {
		e.audio.Call("addEventListener", name, e.heard)
	}
	go func() {
		if here().Space(src) == "" {
			if !e.closed {
				e.audio.Set("src", src)
			}
			return
		}
		// An element can't say that the address is at home, but fetch can.
		blob, err := download(ctx, src, func() { tell(player.SoundEvent{Kind: player.SoundLoads}) })
		if e.closed {
			return
		}
		if err != nil {
			tell(player.SoundEvent{Kind: player.SoundFailed, Why: err.Error()})
			return
		}
		e.blob = window.Get("URL").Call("createObjectURL", blob).String()
		e.audio.Set("src", e.blob)
	}()
	return e
}

func (e *element) event(name string) {
	if e.closed {
		return
	}
	say := func(k player.SoundKind) { e.tell(player.SoundEvent{Kind: k}) }
	switch name {
	case "canplay":
		if e.ready {
			say(player.SoundGoesOn)
			return
		}
		e.ready = true
		length := e.audio.Get("duration").Float()
		if math.IsNaN(length) || math.IsInf(length, 0) {
			length = 0
		}
		e.tell(player.SoundEvent{Kind: player.SoundReady, Length: length})
	case "progress":
		say(player.SoundLoads)
	case "waiting":
		if e.started {
			say(player.SoundWaits)
		}
	case "playing":
		say(player.SoundGoesOn)
	case "ended":
		say(player.SoundEnded)
	case "error":
		why := "it can't be loaded"
		if err := e.audio.Get("error"); !err.IsNull() {
			switch err.Get("code").Int() {
			case 2:
				why = "the connection was lost"
			case 3, 4:
				why = "the browser can't play this file"
			}
		}
		e.tell(player.SoundEvent{Kind: player.SoundFailed, Why: why})
	}
}

func (e *element) Start(_, from float64) {
	if e.audio.Get("currentTime").Float() != from {
		e.audio.Set("currentTime", from)
	}
	e.started, e.d.plays = true, e
	if !e.d.paused {
		e.play()
	}
}

func (e *element) play() {
	go func() {
		_, err := await(e.audio.Call("play"))
		if f, ok := err.(failure); ok && f.name == "NotAllowedError" && !e.closed {
			e.tell(player.SoundEvent{Kind: player.SoundBlocked})
		}
	}()
}

func (e *element) Hold()             {}
func (e *element) Position() float64 { return e.audio.Get("currentTime").Float() }
func (e *element) Gain(v float64)    { e.d.glide(e.out, v) }

func (e *element) Close() {
	if e.closed {
		return
	}
	e.closed = true
	e.cancel()
	if e.d.plays == e {
		e.d.plays = nil
	}
	for _, name := range events {
		e.audio.Call("removeEventListener", name, e.heard)
	}
	e.audio.Call("pause")
	e.audio.Call("removeAttribute", "src")
	e.audio.Call("load") // lets go of the connection
	e.node.Call("disconnect")
	e.out.Call("disconnect")
	if e.blob != "" {
		window.Get("URL").Call("revokeObjectURL", e.blob)
	}
	e.heard.Release()
}

// decoded is a track that is in memory as a whole.
type decoded struct {
	d        *deck
	out      js.Value
	tell     func(player.SoundEvent)
	cancel   context.CancelFunc
	buffer   js.Value
	source   js.Value // plays it, or will; undefined if none
	ended    js.Func
	at, from float64
	closed   bool
}

func (d *deck) decode(src string, tell func(player.SoundEvent)) *decoded {
	ctx, cancel := context.WithCancel(context.Background())
	s := &decoded{d: d, out: d.gain(), tell: tell, cancel: cancel}
	s.ended = js.FuncOf(func(this js.Value, _ []js.Value) any {
		if !s.closed && this.Equal(s.source) {
			tell(player.SoundEvent{Kind: player.SoundEnded})
		}
		return nil
	})
	go func() {
		buffer, err := func() (js.Value, error) {
			blob, err := download(ctx, src, func() { tell(player.SoundEvent{Kind: player.SoundLoads}) })
			if err != nil {
				return blob, err
			}
			b, err := await(blob.Call("arrayBuffer"))
			if err != nil {
				return b, err
			}
			if s.closed {
				return b, errClosed
			}
			return await(d.audio.Call("decodeAudioData", b))
		}()
		if s.closed {
			return
		}
		if err != nil {
			tell(player.SoundEvent{Kind: player.SoundFailed, Why: err.Error()})
			return
		}
		s.buffer = buffer
		tell(player.SoundEvent{Kind: player.SoundReady, Length: buffer.Get("duration").Float()})
	}()
	return s
}

func (s *decoded) Start(at, from float64) {
	s.Hold()
	s.source = s.d.audio.Call("createBufferSource")
	s.source.Set("buffer", s.buffer)
	s.source.Set("onended", s.ended)
	s.source.Call("connect", s.out)
	s.source.Call("start", at, from)
	s.at, s.from = at, from
}

func (s *decoded) Hold() {
	if !s.source.IsUndefined() {
		s.source.Set("onended", nil)
		s.source.Call("stop")
		s.source.Call("disconnect")
		s.source = js.Undefined()
	}
}

func (s *decoded) Position() float64 { return s.from + s.d.Now() - s.at }
func (s *decoded) Gain(v float64)    { s.d.glide(s.out, v) }

func (s *decoded) Close() {
	if s.closed {
		return
	}
	s.closed = true
	s.cancel()
	s.Hold()
	s.out.Call("disconnect")
	s.buffer = js.Undefined()
	s.ended.Release()
}
