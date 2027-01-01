package player

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// tone returns a WAV file of a loud tone, with ReplayGain values if any.
func tone(length time.Duration, gains map[string]string) []byte {
	const rate = 48000
	var tags bytes.Buffer
	for _, name := range []string{"REPLAYGAIN_TRACK_GAIN", "REPLAYGAIN_ALBUM_GAIN"} {
		if v := gains[name]; v != "" {
			body := "\x00" + name + "\x00" + v
			tags.WriteString("TXXX")
			_ = binary.Write(&tags, binary.BigEndian, uint32(len(body)))
			tags.WriteString("\x00\x00" + body)
		}
	}
	var id3 bytes.Buffer
	if tags.Len() > 0 {
		n := tags.Len()
		id3.WriteString("ID3\x03\x00\x00")
		id3.Write([]byte{byte(n >> 21 & 127), byte(n >> 14 & 127), byte(n >> 7 & 127), byte(n & 127)})
		id3.Write(tags.Bytes())
		if id3.Len()%2 == 1 {
			id3.WriteByte(0)
		}
	}
	n := int(length.Seconds() * rate)
	var b bytes.Buffer
	w := func(vs ...any) {
		for _, v := range vs {
			if s, ok := v.(string); ok {
				b.WriteString(s)
				continue
			}
			_ = binary.Write(&b, binary.LittleEndian, v)
		}
	}
	w("RIFF", uint32(36+n*2+8+id3.Len()), "WAVEfmt ", uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate*2), uint16(2), uint16(16))
	if id3.Len() > 0 {
		w("id3 ", uint32(id3.Len()), id3.String())
	}
	w("data", uint32(n*2))
	for i := range n {
		w(int16(16000 * math.Sin(float64(i)*2*math.Pi*1000/rate)))
	}
	return b.Bytes()
}

// TestGain measures how loud mpv writes four tracks: two of one album, one
// without any values, and one for which only its server has them.
func TestGain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		gain Gain
		want [4]float64 // dB
	}{
		{Gain{Mode: GainOff, Boost: 3}, [4]float64{0, 0, 0, 0}},
		{Gain{Mode: GainTrack}, [4]float64{-12, -3, noGain, -10}},
		{Gain{Mode: GainAlbum, Boost: -2}, [4]float64{-11, -11, noGain - 2, -16}},
		{Gain{Mode: GainAuto}, [4]float64{-9, -9, noGain, -10}},
		{Gain{Mode: GainTrack, Boost: 12}, [4]float64{0, 0, noGain + 12, -3}}, // without clipping
	} {
		t.Run(fmt.Sprint(c.gain), func(t *testing.T) {
			t.Parallel()
			p, dir := silent(t)
			out := filepath.Join(dir, "out.pcm")
			// Append, as mpv opens its output again if a track comes late.
			p.o.Args = []string{"--ao=pcm", "--ao-pcm-waveheader=no", "--ao-pcm-append=yes", "--audio-format=s16", "--ao-pcm-file=" + out}
			var ts []music.Track
			for i, gains := range []map[string]string{
				{"REPLAYGAIN_TRACK_GAIN": "-12.00 dB", "REPLAYGAIN_ALBUM_GAIN": "-9.00 dB"},
				{"REPLAYGAIN_TRACK_GAIN": "-3.00 dB", "REPLAYGAIN_ALBUM_GAIN": "-9.00 dB"}, nil, nil,
			} {
				id := fmt.Sprint(i)
				if err := os.WriteFile(filepath.Join(dir, id+".wav"), tone(2*time.Second, gains), 0o600); err != nil {
					t.Fatal(err)
				}
				tr := music.Track{ID: id, AlbumID: fmt.Sprint("album ", max(i-1, 0)), Length: 2 * time.Second}
				if i == 3 {
					tr.TrackGain, tr.AlbumGain = &music.Gain{DB: -10, Peak: 1.4125}, &music.Gain{DB: -14}
				}
				ts = append(ts, tr)
			}
			p.SetGain(c.gain)
			if err := p.Play(ts, 0); err != nil {
				t.Fatal(err)
			}
			wait(t, p, "end", func(s State) bool { return !s.Playing })
			p.Close()
			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := len(raw), 4*2*48000*2; got < want*98/100 || got > want*102/100 {
				t.Fatalf("%d bytes of sound, want %d", got, want)
			}
			for i, want := range c.want {
				peak := 0
				from, to := len(raw)*(3*i+1)/12, len(raw)*(3*i+2)/12 // its middle
				for at := from &^ 1; at < to-1; at += 2 {
					peak = max(peak, int(int16(binary.LittleEndian.Uint16(raw[at:]))))
				}
				if got := 20 * math.Log10(float64(peak)/16000); math.Abs(got-want) > 0.3 {
					t.Errorf("track %d is %.1f dB louder than its file, want %.1f", i, got, want)
				}
			}
		})
	}
}

func TestGainBesideAlbum(t *testing.T) {
	tr := func(album string) music.Track { return music.Track{Library: "L", AlbumID: album} }
	p := New(Options{}, Saved{Queue: []music.Track{tr("a"), tr("x"), tr("a"), tr("b"), tr("a")}, Added: []int{1}})
	defer p.Close()
	p.gain.Mode = GainAuto
	got := ""
	for _, it := range p.queue {
		got += p.gainOf(it) + " "
	}
	// The second is added by hand between two tracks of an album.
	if want := "album track album track track "; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}
