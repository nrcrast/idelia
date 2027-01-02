package player

import (
	"math"

	"github.com/nrcrast/idelia/internal/music"
)

// Gain is how the loudness that is written in the files (ReplayGain) is used.
type Gain struct {
	Mode GainMode
	// Boost makes everything louder or quieter by so many decibels. It does
	// nothing when gain is off.
	Boost int
}

// GainMode says which of the two values of a file counts.
type GainMode string

const (
	GainOff GainMode = "off"
	// GainAuto is GainAlbum for a track beside others of its album, and
	// GainTrack for all else, such as a shuffle.
	GainAuto  GainMode = "auto"
	GainTrack GainMode = "track" // each track is as loud as any other
	GainAlbum GainMode = "album" // each album is; quiet tracks on it stay quiet
)

// noGain is for files that don't say how loud they are: about what most
// others get, so that they aren't much louder.
const noGain = -6

// SetGain changes how loudness is evened out, also of what plays now.
func (p *Player) SetGain(g Gain) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gain = g
	if p.mpv == nil {
		return
	}
	p.sendGain()
	if p.cur != nil && p.state.Playing {
		p.mpv.send(nil, "set_property", "replaygain", p.gainOf(p.cur))
		p.mpv.send(nil, "set_property", "replaygain-fallback", p.untold(p.cur))
		if p.begun {
			p.prepare() // the next one was prepared with the old settings
		}
	}
}

// sendGain tells mpv what is the same for all tracks. It turns a track down
// further if it would clip.
func (p *Player) sendGain() {
	boost := p.gain.Boost
	if p.gainOf(nil) == "no" {
		boost = 0
	}
	p.mpv.send(nil, "set_property", "replaygain-preamp", boost)
}

// untold is how many decibels mpv adds to a track whose file has no values:
// what its server has measured, or about what most others get.
func (p *Player) untold(it *item) float64 {
	mode := p.gainOf(it)
	if mode == "no" { // mpv would use it nevertheless
		return 0
	}
	g := choose(it.Track, mode)
	if g == nil {
		return float64(noGain + p.gain.Boost)
	}
	db := g.DB + float64(p.gain.Boost)
	if g.Peak > 0 {
		db = min(db, -20*math.Log10(g.Peak)) // or it would clip
	}
	return db
}

// choose returns the value that counts in a mode, or the other one if there is
// only that.
func choose(t music.Track, mode string) *music.Gain {
	if mode == "album" && t.AlbumGain != nil || t.TrackGain == nil {
		return t.AlbumGain
	}
	return t.TrackGain
}

// gainOf returns mpv's setting for a track, or for none.
func (p *Player) gainOf(it *item) string {
	switch p.gain.Mode {
	case GainTrack, GainAlbum:
		return string(p.gain.Mode)
	case GainAuto:
		if p.besideItsAlbum(it) {
			return string(GainAlbum)
		}
		return string(GainTrack)
	}
	return "no"
}

// besideItsAlbum reports whether the track before or after is from the same
// album. What the user added in between doesn't count.
func (p *Player) besideItsAlbum(it *item) bool {
	if it == nil {
		return false
	}
	at := p.index(it)
	if at < 0 || it.AlbumID == "" {
		return false
	}
	for _, by := range []int{-1, 1} {
		i := at + by
		for !it.mine && i >= 0 && i < len(p.queue) && p.queue[i].mine {
			i += by
		}
		if i >= 0 && i < len(p.queue) && p.queue[i].Library == it.Library && p.queue[i].AlbumID == it.AlbumID {
			return true
		}
	}
	return false
}
