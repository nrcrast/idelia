package ui

import (
	"slices"
	"testing"
)

func TestShare(t *testing.T) {
	no := []bool{false, false, false, false}
	for _, c := range []struct {
		counts []int
		whole  []bool
		lines  int
		want   []int
	}{
		{[]int{25, 6, 1, 20}, no, 5, []int{2, 2, 1, 2}},  // at least two
		{[]int{25, 6, 1, 20}, no, 23, []int{4, 4, 1, 4}}, // evenly
		{[]int{25, 6, 1, 20}, no, 100, []int{25, 6, 1, 20}},
		{[]int{25, 3, 1}, no, 5, []int{2, 3, 1}}, // never "1 more"
		{[]int{25, 6, 1}, []bool{true, false, false}, 5, []int{25, 2, 1}},
		{nil, nil, 10, []int{}},
	} {
		if got := portion(c.counts, c.whole, c.lines); !slices.Equal(got, c.want) {
			t.Errorf("%v in %d: %v, want %v", c.counts, c.lines, got, c.want)
		}
	}
	// What is shown fits, once there is room for the least.
	for lines := 20; lines < 80; lines++ {
		counts := []int{25, 6, 1, 20}
		used := -1
		for i, n := range portion(counts, no, lines) {
			used += 2 + n
			if n < counts[i] {
				used++
			}
			if counts[i]-n == 1 {
				t.Errorf("%d lines: 1 more", lines)
			}
		}
		if used > lines {
			t.Errorf("%d lines: %d used", lines, used)
		}
	}
}
