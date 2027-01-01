package plex

import (
	"cmp"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// The parts of the server's answers idelia uses.
type (
	container struct {
		Size      int         `json:"size"`
		Total     int         `json:"totalSize"`
		Directory []directory `json:"Directory"`
		Metadata  []metadata  `json:"Metadata"`
		Hub       []struct {
			Type     string     `json:"type"`
			Metadata []metadata `json:"Metadata"`
		} `json:"Hub"`
	}
	directory struct {
		Key        string `json:"key"`
		Type       string `json:"type"`
		Title      string `json:"title"`
		Scanned    int64  `json:"scannedAt"`
		Refreshing truth  `json:"refreshing"`
	}
	// metadata is an artist, an album, a track or a playlist.
	metadata struct {
		Key         string `json:"ratingKey"`
		Type        string `json:"type"`
		Title       string `json:"title"`
		Original    string `json:"originalTitle"` // a track's artist, if it isn't the album's
		Parent      string `json:"parentTitle"`
		ParentKey   string `json:"parentRatingKey"`
		ParentThumb string `json:"parentThumb"`
		Grandparent string `json:"grandparentTitle"`
		Thumb       string `json:"thumb"`
		Section     text   `json:"librarySectionID"`
		Score       value  `json:"score"` // in a search: how well it matches, up to 1
		Index       int    `json:"index"`
		ParentIndex int    `json:"parentIndex"`
		Year        int    `json:"year"`
		Leaves      int    `json:"leafCount"`
		Duration    int64  `json:"duration"` // ms
		Added       int64  `json:"addedAt"`
		Viewed      int64  `json:"lastViewedAt"`
		Views       int    `json:"viewCount"`
		Updated     int64  `json:"updatedAt"`
		Children    int    `json:"childCount"`
		Smart       truth  `json:"smart"`          // a playlist that is filled by rules
		Item        int64  `json:"playlistItemID"` // a place in a playlist
		Guid        guids  `json:"Guid"`
		Similar     []struct {
			Tag string `json:"tag"`
		} `json:"Similar"`
		Genre []struct {
			Tag string `json:"tag"`
		} `json:"Genre"`
		Media []struct {
			Codec     string `json:"audioCodec"`
			Container string `json:"container"`
			Part      []part `json:"Part"`
		} `json:"Media"`
	}
	part struct {
		Key    string   `json:"key"`
		Stream []stream `json:"Stream"`
	}
	stream struct {
		Type      int    `json:"streamType"`
		Key       string `json:"key"`
		Loudness  *value `json:"loudness"`
		Peak      value  `json:"peak"`
		AlbumGain *value `json:"albumGain"`
		AlbumPeak value  `json:"albumPeak"`
	}
	// text is a text or a number.
	text string
	// guids are IDs elsewhere. Plex has "guid", a text, beside "Guid", and Go
	// takes both for the same.
	guids []struct {
		ID string `json:"id"`
	}
	// truth is a yes or no, which Plex writes in several ways.
	truth bool
	// value is a number, which Plex writes as a text.
	value float64
)

func (t *text) UnmarshalJSON(b []byte) error { *t = text(strings.Trim(string(b), `"`)); return nil }

func (v *value) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		f = 0
	}
	*v = value(f)
	return nil
}

func (g *guids) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '[' {
		return nil
	}
	type list guids
	return json.Unmarshal(b, (*list)(g))
}

func (t *truth) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*t = s == "1" || s == "true"
	return nil
}

func date(s int64) time.Time {
	if s <= 0 {
		return time.Time{}
	}
	return time.Unix(s, 0)
}

func (m metadata) album() music.Album {
	a := music.Album{ID: m.Key, Title: music.Printable(m.Title), Artist: music.Printable(m.Parent), Year: m.Year, Tracks: m.Leaves,
		Length: time.Duration(m.Duration) * time.Millisecond, Added: date(m.Added), Changed: date(m.Added), Plays: m.Views, Played: date(m.Viewed)}
	for _, g := range m.Genre {
		a.Genres = append(a.Genres, g.Tag)
	}
	return a
}

// part returns the file that plays, or nil.
func (m metadata) part() *part {
	for _, x := range m.Media {
		if len(x.Part) > 0 {
			return &x.Part[0]
		}
	}
	return nil
}

func (m metadata) track(library string) music.Track {
	t := music.Track{ID: m.Key, Title: music.Printable(m.Title), Artist: music.Printable(cmp.Or(m.Original, m.Grandparent)),
		Album: music.Printable(m.Parent), AlbumID: m.ParentKey, Disc: m.ParentIndex, Number: m.Index,
		Length: time.Duration(m.Duration) * time.Millisecond, Library: library, Cover: cmp.Or(m.ParentThumb, m.Thumb)}
	for _, x := range m.Media {
		if len(x.Part) == 0 {
			continue
		}
		t.Format, t.Lossless = format(x.Codec, x.Container)
		for _, s := range x.Part[0].Stream {
			if s.Type == 2 {
				t.TrackGain, t.AlbumGain = s.gains()
				break
			}
		}
		break
	}
	return t
}

func format(codec, container string) (name string, lossless bool) {
	codec = strings.ToLower(codec)
	switch {
	case codec == "flac", codec == "alac", codec == "wavpack", codec == "ape", codec == "tta", strings.HasPrefix(codec, "pcm"), strings.HasPrefix(codec, "dsd"):
		lossless = true
	}
	if name = codec; name == "" || strings.HasPrefix(name, "pcm") {
		name = container
	}
	return strings.ToUpper(music.Printable(name)), lossless
}

// gains returns ReplayGain values, as far as Plex has measured the file. What
// it calls the gain of a track is the album's, so that one comes from the
// loudness.
func (s stream) gains() (track, album *music.Gain) {
	if s.Loudness != nil && *s.Loudness != 0 {
		track = sane(reference-float64(*s.Loudness), float64(s.Peak))
	}
	if s.AlbumGain != nil {
		album = sane(float64(*s.AlbumGain), float64(s.AlbumPeak))
	}
	return track, album
}

// sane leaves out values that no music has. A broken file can lead to them,
// and would silence its whole album.
func sane(db, peak float64) *music.Gain {
	if db < -30 || db > 40 || peak < 0 {
		return nil
	}
	if peak > 4 {
		peak = 0
	}
	return &music.Gain{DB: db, Peak: peak}
}
