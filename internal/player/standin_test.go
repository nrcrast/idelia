package player

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// fakeDeck is a browser that makes no sound. It reads WAV files.
type fakeDeck struct {
	exact bool
	slow  string // the end of an address that takes longer

	mu     sync.Mutex
	base   time.Time
	still  time.Duration // how long it was paused so far
	since  time.Time     // of this pause
	paused bool
	volume float64
	open   []*fakeSound // not closed
	starts []string     // of sounds there as a whole
	whose  []string     // the names of their files
	kinds  []string     // how each was opened
	most   int          // the most sounds that were open as a whole at once
}

type fakeSound struct {
	d        *fakeDeck
	src      string
	whole    bool
	tell     func(SoundEvent)
	length   float64
	set      bool
	at, from float64
	gain     float64
	ended    bool
}

func newFakeDeck(exact bool) *fakeDeck { return &fakeDeck{exact: exact, base: time.Now()} }

func (d *fakeDeck) now() float64 {
	t := time.Now()
	if d.paused {
		t = d.since
	}
	return (t.Sub(d.base) - d.still).Seconds()
}

func (d *fakeDeck) Now() float64     { d.mu.Lock(); defer d.mu.Unlock(); return d.now() }
func (d *fakeDeck) Exact() bool      { return d.exact }
func (d *fakeDeck) Volume(v float64) { d.mu.Lock(); defer d.mu.Unlock(); d.volume = v }

func (d *fakeDeck) Pause(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case on && !d.paused:
		d.since = time.Now()
	case !on && d.paused:
		d.still += time.Since(d.since)
	}
	d.paused = on
}

func (d *fakeDeck) Open(src string, whole bool, tell func(SoundEvent)) Sound {
	s := &fakeSound{d: d, src: src, whole: whole, tell: tell}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.open = append(d.open, s)
	d.kinds = append(d.kinds, fmt.Sprintf("%s %v", src[strings.LastIndex(src, "/")+1:], whole))
	n := 0
	for _, o := range d.open {
		if o.whole {
			n++
		}
	}
	d.most = max(d.most, n)
	go s.run()
	return s
}

func (s *fakeSound) read() ([]byte, error) {
	if !strings.HasPrefix(s.src, "http") {
		return os.ReadFile(s.src)
	}
	r, err := http.Get(s.src)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return io.ReadAll(r.Body)
}

func (s *fakeSound) run() {
	if s.d.slow != "" && strings.HasSuffix(s.src, s.d.slow) {
		time.Sleep(200 * time.Millisecond)
	}
	b, err := s.read()
	if err != nil || len(b) < 44 || s.whole && strings.Contains(s.src, "odd") {
		s.tell(SoundEvent{Kind: SoundFailed, Why: "the browser can't play it"})
		return
	}
	rate := float64(binary.LittleEndian.Uint32(b[28:]))
	says, has := float64(binary.LittleEndian.Uint32(b[40:]))/rate, float64(len(b)-44)/rate
	if s.whole {
		says = has
	}
	s.d.mu.Lock()
	s.length = has
	s.d.mu.Unlock()
	s.tell(SoundEvent{Kind: SoundReady, Length: says})
	for {
		time.Sleep(3 * time.Millisecond)
		s.d.mu.Lock()
		here := false
		for _, o := range s.d.open {
			here = here || o == s
		}
		over := s.set && !s.ended && s.from+s.d.now()-s.at >= s.length
		if over {
			s.ended = true
		}
		s.d.mu.Unlock()
		if !here {
			return
		}
		if over {
			s.tell(SoundEvent{Kind: SoundEnded})
		}
	}
}

func (s *fakeSound) Start(at, from float64) {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	s.set, s.ended, s.at, s.from = true, false, at, from
	if s.whole {
		s.d.starts = append(s.d.starts, fmt.Sprintf("%.3f+%.3f", at, s.length-from))
		s.d.whose = append(s.d.whose, s.src[strings.LastIndex(s.src, "/")+1:])
	}
}
func (s *fakeSound) Hold() { s.d.mu.Lock(); defer s.d.mu.Unlock(); s.set = false }
func (s *fakeSound) Position() float64 {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	if !s.set {
		return 0
	}
	return min(max(s.from+s.d.now()-s.at, 0), s.length)
}
func (s *fakeSound) Gain(v float64) { s.d.mu.Lock(); defer s.d.mu.Unlock(); s.gain = v }
func (s *fakeSound) Close() {
	s.d.mu.Lock()
	defer s.d.mu.Unlock()
	for i, o := range s.d.open {
		if o == s {
			s.d.open = append(s.d.open[:i:i], s.d.open[i+1:]...)
			return
		}
	}
}

// inPage returns the deck for a test that runs with the stand-in, or nil.
func inPage(t testing.TB) Deck {
	switch {
	case strings.HasPrefix(t.Name(), "TestInPage/elements/"):
		return newFakeDeck(false)
	case strings.HasPrefix(t.Name(), "TestInPage/decoded/"):
		return newFakeDeck(true)
	}
	return nil
}

// TestInPage runs the tests of what a player does with mpv's stand-in.
func TestInPage(t *testing.T) {
	for _, way := range []string{"elements", "decoded"} {
		t.Run(way, func(t *testing.T) {
			for name, test := range map[string]func(*testing.T){
				"PlaysThroughAndStops": TestPlaysThroughAndStops, "Controls": TestControls, "PausedNextPlays": TestPausedNextPlays,
				"MissingFilesAreSkipped": TestMissingFilesAreSkipped, "StopsAfterThreeFailures": TestStopsAfterThreeFailures,
				"Gapless": TestGapless, "EditingWhilePlaying": TestEditingWhilePlaying, "EditingAtTheEndOfTracks": TestEditingAtTheEndOfTracks,
				"QueueWhenStopped": TestQueueWhenStopped, "SeekAndReports": TestSeekAndReports, "WhatIsAddedByHandStays": TestWhatIsAddedByHandStays,
				"LibraryGoneStopsAndGoesOnThere": TestLibraryGoneStopsAndGoesOnThere, "NothingPlayable": TestNothingPlayable,
				"HangingFolder": TestHangingFolder, "ShortFile": TestShortFile, "Repeat": TestRepeat,
				"ShuffleKeepsUpNext": TestShuffleKeepsUpNext, "GoesOnWhereItWas": TestGoesOnWhereItWas, "JumpWhileLoading": TestJumpWhileLoading,
			} {
				t.Run(name, test)
			}
		})
	}
}

func withDeck(t *testing.T, d *fakeDeck) (*Player, string) {
	dir := t.TempDir()
	p := New(Options{Deck: d, Source: func(t music.Track) (string, error) { return dir + "/" + t.ID + ".wav", nil }}, Saved{Volume: 100})
	t.Cleanup(p.Close)
	return p, dir
}

// Each track begins exactly when the one before ends, also after a pause and
// a jump within a track. That may come before the next one is loaded.
func TestStartsExactly(t *testing.T) {
	for _, slow := range []string{"", "d.wav"} {
		t.Run("slow "+slow, func(t *testing.T) { t.Parallel(); startsExactly(t, slow) })
	}
}

func startsExactly(t *testing.T, slow string) {
	d := newFakeDeck(true)
	d.slow = slow
	p, dir := withDeck(t, d)
	if err := p.Play(files(t, dir, 1500*time.Millisecond, "a", "b", "c", "d"), 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "b", on("b"))
	_ = p.TogglePause()
	time.Sleep(400 * time.Millisecond)
	_ = p.TogglePause()
	wait(t, p, "c", on("c"))
	p.Seek(500 * time.Millisecond)
	wait(t, p, "end", func(s State) bool { return !s.Playing })
	d.mu.Lock()
	defer d.mu.Unlock()
	if got := strings.Join(d.kinds, ", "); got != "a.wav false, b.wav true, c.wav true, d.wav true" {
		t.Errorf("opened %s", got)
	}
	if d.most > 2 {
		t.Errorf("%d decoded tracks at once", d.most)
	}
	// A start may be moved, so there can be several of a track.
	at, ends := map[string][]float64{}, map[string]float64{}
	for i, x := range d.starts {
		var from, left float64
		if _, err := fmt.Sscanf(x, "%f+%f", &from, &left); err != nil {
			t.Fatal(err)
		}
		at[d.whose[i]], ends[d.whose[i]] = append(at[d.whose[i]], from), from+left
	}
	b, c, last := at["b.wav"], at["c.wav"], at["d.wav"]
	if len(b) == 0 || len(c) < 2 || len(last) == 0 {
		t.Fatalf("starts %v of %v", d.starts, d.whose)
	}
	if !slices.ContainsFunc(c, func(x float64) bool { return math.Abs(x-ends["b.wav"]) < 0.002 }) {
		t.Errorf("c didn't begin when b ended, at %.3f: %v of %v", ends["b.wav"], d.starts, d.whose)
	}
	if x := last[len(last)-1]; math.Abs(x-ends["c.wav"]) > 0.002 {
		t.Errorf("d began at %.3f and c ended at %.3f: %v of %v", x, ends["c.wav"], d.starts, d.whose)
	}
	if len(d.open) != 0 {
		t.Errorf("%d sounds are still there", len(d.open))
	}
}

// What is loaded beforehand follows the queue, and isn't kept.
func TestLoadedAhead(t *testing.T) {
	t.Parallel()
	d := newFakeDeck(true)
	p, dir := withDeck(t, d)
	ts := files(t, dir, time.Minute, "a", "b", "c", "odd")
	ts[2].Length = 11 * time.Minute
	if err := p.Play(ts[:2], 0); err != nil {
		t.Fatal(err)
	}
	has := func(want string) {
		t.Helper()
		var got string
		for range 300 {
			d.mu.Lock()
			var all []string
			for _, s := range d.open {
				all = append(all, fmt.Sprintf("%s %v", strings.TrimSuffix(s.src[strings.LastIndex(s.src, "/")+1:], ".wav"), s.whole))
			}
			d.mu.Unlock()
			if got = strings.Join(all, ", "); got == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("there are %q, want %q", got, want)
	}
	has("a false, b true")
	p.Add(ts[2:3], true)
	has("a false, c false") // too long
	p.Remove(1)
	has("a false, b true")
	p.Add(ts[3:], true)
	has("a false, odd false") // can't be decoded, but perhaps played
	p.Clear()
	has("")
}

func TestLoudness(t *testing.T) {
	t.Parallel()
	d := newFakeDeck(true)
	p, dir := withDeck(t, d)
	ts := files(t, dir, time.Minute, "a", "b", "c")
	ts[0].AlbumID, ts[1].AlbumID = "x", "x"
	ts[0].TrackGain, ts[0].AlbumGain = &music.Gain{DB: -12, Peak: 0.5}, &music.Gain{DB: -9, Peak: 1}
	ts[1].TrackGain, ts[1].AlbumGain = &music.Gain{DB: 4, Peak: 0.8}, &music.Gain{DB: -9, Peak: 1}
	if err := p.Play(ts, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	loud := func(id string, g Gain, want float64) {
		t.Helper()
		p.SetGain(g)
		var got float64
		for range 200 {
			d.mu.Lock()
			for _, s := range d.open {
				if strings.HasSuffix(s.src, "/"+id+".wav") {
					got = 20 * math.Log10(s.gain)
				}
			}
			d.mu.Unlock()
			if math.Abs(got-want) < 0.01 {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Errorf("%s with %v: %.2f dB, want %.2f", id, g, got, want)
	}
	loud("a", Gain{Mode: GainOff, Boost: 3}, 0)
	loud("a", Gain{Mode: GainTrack}, -12)
	loud("a", Gain{Mode: GainTrack, Boost: 5}, -7)
	loud("a", Gain{Mode: GainAlbum, Boost: -2}, -11)
	loud("a", Gain{Mode: GainAuto}, -9)
	loud("b", Gain{Mode: GainAuto}, -9)
	loud("b", Gain{Mode: GainTrack}, 20*math.Log10(1/0.8)) // 4 dB would clip
	p.Next()
	wait(t, p, "b", on("b"))
	loud("c", Gain{Mode: GainAuto}, noGain)
	loud("c", Gain{Mode: GainAlbum, Boost: 2}, noGain+2)
	loud("c", Gain{Mode: GainOff}, 0)
	p.ChangeVolume(-50)
	for range 100 {
		d.mu.Lock()
		v := d.volume
		d.mu.Unlock()
		if v == 0.125 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("the volume didn't change")
}
