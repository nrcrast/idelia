package subsonic_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nrcrast/idelia/internal/music"
)

func TestGain(t *testing.T) {
	for _, c := range []struct{ json, track, album string }{
		{`"title":"x"`, "none", "none"},
		{`"replayGain":{}`, "none", "none"},
		{`"replayGain":{"trackGain":0,"trackPeak":1,"albumGain":0,"albumPeak":1}`, "none", "none"}, // Navidrome, without tags
		{`"replayGain":{"trackGain":-7.5,"trackPeak":0.98,"albumGain":-6}`, "{-7.5 0.98}", "{-6 0}"},
		{`"replayGain":{"trackGain":0,"trackPeak":0.9}`, "{0 0.9}", "none"},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"1",%s}]}}}`, c.json)
		}))
		cl, _ := client(t, s.URL, "x")
		ts, err := cl.Search(ctx, "x")
		s.Close()
		if err != nil || len(ts) != 1 {
			t.Fatal(ts, err)
		}
		text := func(g *music.Gain) string {
			if g == nil {
				return "none"
			}
			return fmt.Sprint(*g)
		}
		if got := ts[0]; text(got.TrackGain) != c.track || text(got.AlbumGain) != c.album {
			t.Errorf("%s: track %s, album %s", c.json, text(got.TrackGain), text(got.AlbumGain))
		}
	}
}
