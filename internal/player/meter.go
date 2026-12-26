package player

import "time"

// countAfter is when a long track counts as played.
const countAfter = 4 * time.Minute

// meter measures how much of a track was heard, and says when it counts as
// played: after half of it, or 4 minutes. Parts that were jumped over don't
// count.
type meter struct {
	heard   time.Duration
	last    time.Duration
	known   bool // last is where the listener was a moment ago
	counted bool
}

// jump tells that the position changes without anything being heard.
func (m *meter) jump() { m.known = false }

// at takes the current position, and reports whether the track counts as
// played from now on. That happens once.
func (m *meter) at(pos, length time.Duration) bool {
	if d := pos - m.last; m.known && d > 0 && d < 2*time.Second {
		m.heard += d
	}
	m.last, m.known = pos, true
	enough := countAfter
	if length > 0 {
		enough = min(enough, length/2)
	}
	if m.counted || m.heard < enough {
		return false
	}
	m.counted = true
	return true
}
