package ui

import (
	"testing"

	"github.com/nrcrast/idelia/internal/music"
)

func TestSong(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"Ann", "Song"}: "Ann Song",
		{"Ann feat. Bob", "Song (2011 Remaster)"}: "Ann Song",
		{"Ann", "Song - Remastered 2009"}:         "Ann Song",
		{"Ann", "Song (Live at Home) [Mono]"}:     "Ann Song",
		{"Ann", "Song (feat. Bob)"}:               "Ann Song",
		{"Ann", "Song (And What Came After)"}:     "Ann Song (And What Came After)",
		{"Ann", "Alive - A Story"}:                "Ann Alive - A Story",
		{"Ann", "Live Forever"}:                   "Ann Live Forever",
		{"Ann", "(Live)"}:                         "Ann (Live)",
		{"", "Song"}:                              "Song",
	} {
		if got := song(music.Track{Artist: in[0], Title: in[1]}); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
}
