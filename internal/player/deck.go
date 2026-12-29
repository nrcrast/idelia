package player

// Deck makes the sound where there is no mpv: in a page, the browser. Its
// times are in seconds. A Deck must not call tell before Open has returned.
type Deck interface {
	// Now is the time on the clock that Sound.Start goes by. The clock stands
	// still during a pause.
	Now() float64
	Pause(on bool)
	// Volume sets how loud everything is: 1 is unchanged.
	Volume(v float64)
	// Exact reports whether a sound that is there as a whole starts exactly
	// when it is told to. Without that, nothing is opened as a whole.
	Exact() bool
	// Open begins to get the sound at an address, and tells what comes of
	// it. As a whole it is decoded beforehand.
	Open(src string, whole bool, tell func(SoundEvent)) Sound
}

// Sound is one track on a Deck.
type Sound interface {
	// Start plays it from a place in it, at a time on the clock that has come
	// or, for one there as a whole, will come. It replaces an earlier Start.
	Start(at, from float64)
	// Hold takes back a Start whose time hasn't come.
	Hold()
	// Position is the place that is heard now.
	Position() float64
	// Gain sets how loud this one is.
	Gain(v float64)
	Close()
}

// SoundEvent is what a Deck tells about a Sound.
type SoundEvent struct {
	Kind   SoundKind
	Length float64 // for SoundReady; 0 if it isn't known
	Why    string  // for SoundFailed
}

// SoundKind says what has happened.
type SoundKind int

const (
	SoundReady   SoundKind = iota // Start can play it at once
	SoundLoads                    // more of it has come
	SoundWaits                    // it stopped, as no more has come
	SoundGoesOn                   // after SoundWaits
	SoundEnded                    // it was played to its end
	SoundFailed                   // it can't be played
	SoundBlocked                  // the browser wants a key or a click first
)
