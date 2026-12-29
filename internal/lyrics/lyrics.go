// Package lyrics reads the words of songs, with or without times.
package lyrics

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// MaxBytes is the longest text that is read.
const MaxBytes = 1 << 20

// Line is a line, and when it is sung if that is known.
type Line struct {
	At   time.Duration
	Text string
}

// Lyrics are the words of a song. Lines are in the order of their times if
// Timed.
type Lyrics struct {
	Timed bool
	Lines []Line
}

var (
	stamp = regexp.MustCompile(`^\s*\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	word  = regexp.MustCompile(`<\d{1,3}:\d{1,2}(?:[.:]\d{1,3})?>`) // times of single words
	about = regexp.MustCompile(`^\s*\[([a-zA-Z#]+):(.*)\]\s*$`)
)

// Parse reads plain text, or the LRC format: "[01:23.45] text". Without any
// words it returns nil.
func Parse(text string) *Lyrics {
	text = strings.TrimPrefix(text[:min(len(text), MaxBytes)], "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var timed, plain []Line
	var offset time.Duration
	for _, l := range strings.Split(text, "\n") {
		var at []time.Duration
		rest := l
		for {
			m := stamp.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			at, rest = append(at, clock(m[1], m[2], m[3])), rest[len(m[0]):]
		}
		if len(at) == 0 {
			if m := about.FindStringSubmatch(l); m != nil {
				if strings.EqualFold(m[1], "offset") { // positive is earlier
					ms, _ := strconv.Atoi(strings.TrimSpace(m[2]))
					offset = time.Duration(ms) * time.Millisecond
				}
				continue
			}
			plain = append(plain, Line{Text: clean(l)})
			continue
		}
		for _, t := range at {
			timed = append(timed, Line{t, clean(word.ReplaceAllString(rest, ""))})
		}
	}
	if len(timed) > 0 {
		for i := range timed {
			timed[i].At -= offset
		}
		return New(true, timed)
	}
	return New(false, plain)
}

// New makes lyrics of lines, or nil if there are no words in them.
func New(timed bool, lines []Line) *Lyrics {
	if timed {
		slices.SortStableFunc(lines, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	}
	empty := func(l Line) bool { return l.Text == "" }
	for !timed && len(lines) > 0 && empty(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && empty(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}
	return &Lyrics{timed, lines}
}

// Now returns the line that is sung at a time, or -1 before the first.
func (l *Lyrics) Now(at time.Duration) int {
	n, _ := slices.BinarySearchFunc(l.Lines, at, func(x Line, at time.Duration) int {
		if x.At <= at {
			return -1
		}
		return 1
	})
	return n - 1
}

func clean(s string) string {
	return strings.TrimSpace(music.Printable(strings.ReplaceAll(s, "\t", " ")))
}

func clock(m, s, part string) time.Duration {
	n := func(s string) time.Duration { x, _ := strconv.Atoi(s); return time.Duration(x) }
	d := n(m)*time.Minute + n(s)*time.Second
	if part != "" {
		d += n((part + "00")[:3]) * time.Millisecond
	}
	return d
}
