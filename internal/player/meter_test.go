package player

import (
	"testing"
	"time"
)

// listen plays from one second to another, in steps of a tenth.
func listen(m *meter, length time.Duration, from, to int) (counted int) {
	for i := from * 10; i <= to*10; i++ {
		if m.at(time.Duration(i)*time.Second/10, length) {
			counted++
		}
	}
	return counted
}

func TestMeter(t *testing.T) {
	min := time.Minute
	for name, c := range map[string]struct {
		length time.Duration
		parts  [][2]int
		want   int
	}{
		"skipped after 10 seconds":    {3 * min, [][2]int{{0, 10}}, 0},
		"just under half":             {3 * min, [][2]int{{0, 89}}, 0},
		"half":                        {3 * min, [][2]int{{0, 91}}, 1},
		"all of it counts once":       {3 * min, [][2]int{{0, 180}}, 1},
		"4 minutes of a long one":     {60 * min, [][2]int{{0, 241}}, 1},
		"under 4 minutes of it":       {60 * min, [][2]int{{0, 239}}, 0},
		"jumped to the end":           {3 * min, [][2]int{{0, 10}, {170, 180}}, 0},
		"half in two parts":           {3 * min, [][2]int{{0, 50}, {100, 145}}, 1},
		"the same part again":         {3 * min, [][2]int{{0, 50}, {0, 45}}, 1},
		"unknown length, 3 minutes":   {0, [][2]int{{0, 180}}, 0},
		"unknown length, 4 and a bit": {0, [][2]int{{0, 245}}, 1},
	} {
		var m meter
		got := 0
		for _, p := range c.parts {
			m.jump()
			got += listen(&m, c.length, p[0], p[1])
		}
		if got != c.want {
			t.Errorf("%s: counted %d times, want %d", name, got, c.want)
		}
	}
}
