package plex

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	artistType = "8"
	trackType  = "10"

	scanEvery = time.Second // between questions whether it is done
	scanStart = 5           // so many answers may come before it starts
)

// Random returns up to n tracks chosen by chance, each as likely as any other.
func (c *Client) Random(ctx context.Context, n int) ([]music.Track, error) {
	keys, err := c.sections(ctx)
	if err != nil {
		return nil, err
	}
	var drawn [][]metadata
	var left []int // tracks that each library has
	for _, k := range keys {
		r, err := c.page(ctx, "/library/sections/"+k+"/all", url.Values{"type": {trackType}, "sort": {"random"}}, 0, min(n, pageSize))
		if err != nil {
			return nil, err
		}
		drawn, left = append(drawn, r.Metadata), append(left, max(r.Total, len(r.Metadata)))
	}
	var ms []metadata
	for len(ms) < n {
		total := 0
		for i := range drawn {
			if len(drawn[i]) == 0 {
				left[i] = 0
			}
			total += left[i]
		}
		if total == 0 {
			break
		}
		at := rand.IntN(total)
		for i := range drawn {
			if at -= left[i]; at < 0 {
				ms, drawn[i] = append(ms, drawn[i][0]), drawn[i][1:]
				left[i]--
				break
			}
		}
	}
	return c.tracks(ctx, ms)
}

// ArtistIDs returns the IDs of the artists with albums, by their names as
// music.Fold gives them. If several have the same, it is the one with the most
// albums.
func (c *Client) ArtistIDs(ctx context.Context) (map[string]string, error) {
	keys, err := c.sections(ctx)
	if err != nil {
		return nil, err
	}
	out, most := map[string]string{}, map[string]int{}
	for _, k := range keys {
		ms, _, err := c.all(ctx, "/library/sections/"+k+"/all", url.Values{"type": {artistType}})
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			if name := music.Fold(m.Title); out[name] == "" || m.Children > most[name] {
				out[name], most[name] = m.Key, m.Children
			}
		}
	}
	return out, nil
}

// SimilarArtists returns the names of artists similar to one, best first,
// also of those that aren't in the library.
func (c *Client) SimilarArtists(ctx context.Context, artistID string) ([]string, error) {
	_, names, err := c.ArtistInfo(ctx, artistID)
	return names, err
}

// ArtistInfo is SimilarArtists with the artist's MusicBrainz ID, if known.
func (c *Client) ArtistInfo(ctx context.Context, artistID string) (mbid string, similar []string, err error) {
	m, err := c.one(ctx, artistID)
	if err != nil {
		return "", nil, err
	}
	for _, g := range m.Guid {
		if id, ok := strings.CutPrefix(g.ID, "mbid://"); ok {
			mbid = id
		}
	}
	for _, s := range m.Similar {
		similar = append(similar, music.Printable(s.Tag))
	}
	return mbid, similar, nil
}

// errWords is for lyrics that the server lists, but can't get from the service
// that has them.
var errWords = errors.New("Plex lists lyrics for it, but can't load them now")

// Lyrics returns the words of a track, or nil if the server has none.
func (c *Client) Lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error) {
	m, err := c.one(ctx, t.ID)
	if errors.Is(err, errGone) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var best *lyrics.Lyrics
	var failed error
	if p := m.part(); p != nil {
		for _, s := range p.Stream {
			if s.Type != 4 || !strings.HasPrefix(s.Key, "/library/streams/") {
				continue
			}
			l, err := c.words(ctx, s.Key)
			if err != nil {
				failed = err // another one may work
			}
			if l != nil && (best == nil || l.Timed && !best.Timed) {
				best = l
			}
		}
	}
	if best == nil {
		return nil, failed
	}
	return best, nil
}

// words reads lyrics, which come as JSON, or as the file is.
func (c *Client) words(ctx context.Context, path string) (*lyrics.Lyrics, error) {
	resp, err := c.ask(ctx, http.MethodGet, path, nil, nil)
	if errors.Is(err, errGone) {
		return nil, errWords
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, lyrics.MaxBytes))
	if err != nil {
		return nil, withoutAddress("the server", err)
	}
	var r struct {
		Container *struct {
			Lyrics []struct {
				Timed truth `json:"timed"`
				Line  []struct {
					Start value `json:"startOffset"` // ms
					Span  []struct {
						Start value  `json:"startOffset"`
						Text  string `json:"text"`
					} `json:"Span"`
				} `json:"Line"`
			} `json:"Lyrics"`
		} `json:"MediaContainer"`
	}
	if json.Unmarshal(b, &r) != nil || r.Container == nil {
		return lyrics.Parse(string(b)), nil
	}
	for _, x := range r.Container.Lyrics {
		var lines []lyrics.Line
		for _, l := range x.Line {
			var text strings.Builder
			at := l.Start
			for i, s := range l.Span {
				if i == 0 {
					at = cmp.Or(at, s.Start)
				}
				text.WriteString(s.Text)
			}
			lines = append(lines, lyrics.Line{At: time.Duration(at) * time.Millisecond, Text: strings.TrimSpace(music.Printable(text.String()))})
		}
		if l := lyrics.New(bool(x.Timed), lines); l != nil {
			return l, nil
		}
	}
	return nil, nil
}

// scans returns the libraries that are meant, and when each was last scanned.
func (c *Client) scans(ctx context.Context) (keys []string, last string, running bool, err error) {
	if keys, err = c.sections(ctx); err != nil {
		return nil, "", false, err
	}
	r, err := c.get(ctx, "/library/sections/all", nil)
	if err != nil {
		return nil, "", false, err
	}
	var at []string
	for _, d := range r.Directory {
		if slices.Contains(keys, url.PathEscape(d.Key)) {
			at = append(at, d.Key+":"+strconv.FormatInt(d.Scanned, 10))
			running = running || bool(d.Refreshing)
		}
	}
	return keys, strings.Join(at, " "), running, nil
}

// LastScan returns something that differs after each scan, or "" while one
// runs.
func (c *Client) LastScan(ctx context.Context) (string, error) {
	_, last, running, err := c.scans(ctx)
	if running {
		last = ""
	}
	return last, err
}

// Scan makes the server look for new and changed files, and returns when it is
// done.
func (c *Client) Scan(ctx context.Context) error {
	keys, before, _, err := c.scans(ctx)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if _, err := c.call(ctx, http.MethodPost, "/library/sections/"+k+"/refresh", nil, nil); err != nil {
			return err
		}
	}
	seen, failures := false, 0
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(scanEvery):
		}
		_, last, running, err := c.scans(ctx)
		switch {
		case err != nil:
			if failures++; failures == 3 { // it may be busy
				return err
			}
			continue
		case running:
			seen = true
		case seen || last != before || i >= scanStart:
			return nil
		}
		failures = 0
	}
}
