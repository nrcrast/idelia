package lyrics

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	s := func(f float64) time.Duration { return time.Duration(f * float64(time.Second)) }
	for name, c := range map[string]struct {
		in   string
		want *Lyrics
	}{
		"nothing":   {"", nil},
		"blank":     {" \n\t\n", nil},
		"only tags": {"[ar: Somebody]\n[ti: Song]", nil},
		"plain":     {"\n\nOne\r\n\r\nTwo\x1b[31m\n\n", &Lyrics{false, []Line{{0, "One"}, {0, ""}, {0, "Two[31m"}}}},
		"brackets":  {"[Chorus]\nLa la", &Lyrics{false, []Line{{0, "[Chorus]"}, {0, "La la"}}}},
		"timed": {"\ufeff[ar:X]\n[00:12.50]Later\n[00:01.2] First\n[01:02:345]Last\nnot timed", &Lyrics{true, []Line{
			{s(1.2), "First"}, {s(12.5), "Later"}, {s(62.345), "Last"}}}},
		"repeated": {"[00:30][00:10]Again\n[00:20]Between", &Lyrics{true, []Line{{s(10), "Again"}, {s(20), "Between"}, {s(30), "Again"}}}},
		"offset":   {"[offset:+500]\n[00:01.00]Early", &Lyrics{true, []Line{{s(0.5), "Early"}}}},
		"words":    {"[00:01.00]<00:01.00>By <00:01.50>word", &Lyrics{true, []Line{{s(1), "By word"}}}},
		"pause":    {"[00:01.00]A\n[00:05.00]\n[00:09.00]B", &Lyrics{true, []Line{{s(1), "A"}, {s(5), ""}, {s(9), "B"}}}},
	} {
		if got := Parse(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	if l := Parse(strings.Repeat("la ", MaxBytes)); l == nil {
		t.Error("a long text is nothing")
	}
}

func TestNow(t *testing.T) {
	l := Parse("[00:01]A\n[00:03]B\n[00:03]C\n[00:05]D")
	for at, want := range map[time.Duration]int{0: -1, 999 * time.Millisecond: -1, time.Second: 0, 2 * time.Second: 0, 3 * time.Second: 2, 4 * time.Second: 2, time.Hour: 3} {
		if got := l.Now(at); got != want {
			t.Errorf("%s: %d, want %d", at, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("[00:01.00]A\n[offset:99999999999999999999]\n[")
	f.Fuzz(func(t *testing.T, s string) {
		if l := Parse(s); l != nil {
			l.Now(time.Second)
		}
	})
}
