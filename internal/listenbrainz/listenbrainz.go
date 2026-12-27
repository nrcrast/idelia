// Package listenbrainz reads listening histories, similar artists and new
// releases from ListenBrainz. It needs no token: all of this is public.
package listenbrainz

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

const (
	timeout = 60 * time.Second
	maxBody = 128 << 20
	tries   = 4
	atOnce  = 4 // requests
	// ListenBrainz allows 30 requests in 10 seconds, and then blocks those who
	// go on, for a while and on all of MetaBrainz's sites.
	spacing  = 400 * time.Millisecond
	reserve  = 5 // requests left to others at the same address
	maxWait  = 60 * time.Second
	page     = 100 // artists of a statistic
	maxStats = 1000
	perPost  = 500
	perGet   = 50
	// The only choice of settings that ListenBrainz itself uses.
	algorithm = "session_based_days_7500_session_300_contribution_5_threshold_10_limit_100_filter_True_skip_30"
)

// ErrNoUser means there is no account with that name.
var ErrNoUser = errors.New("ListenBrainz has no user with that name")

// errDown is also what a blocked address gets, so it isn't tried often.
var errDown = errors.New("can't reach ListenBrainz")

// Client is safe for concurrent use.
type Client struct {
	api, labs, agent string
	http             *http.Client
	slots            chan struct{}
	pause            time.Duration // before trying again, if the server doesn't say
	spacing          time.Duration // between the starts of requests

	mu   sync.Mutex
	next time.Time // no request starts earlier
}

// turn waits until a request may start.
func (c *Client) turn(ctx context.Context) error {
	for {
		c.mu.Lock()
		now := time.Now()
		wait := c.next.Sub(now)
		if wait <= 0 {
			c.next = now.Add(c.spacing)
			c.mu.Unlock()
			return ctx.Err()
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// hold keeps all requests back for a while, not only the one that was refused.
func (c *Client) hold(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := time.Now().Add(d); t.After(c.next) {
		c.next = t
	}
}

// reset returns when the server counts requests anew, if it says so.
func reset(h http.Header) (time.Duration, bool) {
	s, err := strconv.Atoi(h.Get("X-RateLimit-Reset-In"))
	if err != nil || s < 0 {
		return 0, false
	}
	return min(time.Duration(s+1)*time.Second, maxWait), true
}

// New returns a client for the public service.
func New(version string) *Client {
	c := At("https://api.listenbrainz.org", "https://labs.api.listenbrainz.org", version)
	c.spacing = spacing
	return c
}

// At returns a client for other addresses, for tests.
func At(api, labs, version string) *Client {
	return &Client{api: api, labs: labs, agent: "idelia/" + version, http: &http.Client{Timeout: timeout},
		slots: make(chan struct{}, atOnce), pause: 2 * time.Second}
}

// Listen is one play of a track.
type Listen struct {
	At                     time.Time
	Artist, Release, Track string
	ArtistID               string // of the first artist; empty when unknown
}

// Listens returns what a user played since a time, newest first.
func (c *Client) Listens(ctx context.Context, user string, since time.Time) ([]Listen, error) {
	var out []Listen
	before := time.Now().Unix() + 1
	for {
		var r struct {
			Payload struct {
				Listens []struct {
					At    int64 `json:"listened_at"`
					Track struct {
						Artist  string `json:"artist_name"`
						Release string `json:"release_name"`
						Track   string `json:"track_name"`
						Mapping *struct {
							Artists []struct {
								ID   string `json:"artist_mbid"`
								Name string `json:"artist_credit_name"`
							} `json:"artists"`
						} `json:"mbid_mapping"`
					} `json:"track_metadata"`
				} `json:"listens"`
			} `json:"payload"`
		}
		q := url.Values{"count": {"1000"}, "max_ts": {strconv.FormatInt(before, 10)}}
		if err := c.get(ctx, c.api+"/1/user/"+url.PathEscape(user)+"/listens?"+q.Encode(), &r); err != nil {
			return nil, noUser(err)
		}
		for _, l := range r.Payload.Listens {
			if l.At < since.Unix() {
				return out, nil
			}
			x := Listen{At: time.Unix(l.At, 0), Artist: music.Printable(l.Track.Artist),
				Release: music.Printable(l.Track.Release), Track: music.Printable(l.Track.Track)}
			if m := l.Track.Mapping; m != nil && len(m.Artists) > 0 {
				x.ArtistID, x.Artist = m.Artists[0].ID, music.Printable(m.Artists[0].Name)
			}
			out = append(out, x)
			before = min(before, l.At)
		}
		if len(r.Payload.Listens) == 0 {
			return out, nil
		}
	}
}

// Plays is how often a user played an artist.
type Plays struct {
	ID, Name string
	Count    int
}

// Artists returns the artists a user played most, ever, and until when
// ListenBrainz has counted. It knows no more than the first 1,000.
func (c *Client) Artists(ctx context.Context, user string) ([]Plays, time.Time, error) {
	type answer struct {
		Payload struct {
			Artists []struct {
				ID    string `json:"artist_mbid"`
				Name  string `json:"artist_name"`
				Count int    `json:"listen_count"`
			} `json:"artists"`
			Total int   `json:"total_artist_count"`
			To    int64 `json:"to_ts"`
		} `json:"payload"`
	}
	pages := make([]answer, maxStats/page)
	read := func(i int) error {
		q := url.Values{"range": {"all_time"}, "count": {strconv.Itoa(page)}, "offset": {strconv.Itoa(i * page)}}
		return c.get(ctx, c.api+"/1/stats/user/"+url.PathEscape(user)+"/artists?"+q.Encode(), &pages[i])
	}
	if err := read(0); err != nil {
		return nil, time.Time{}, noUser(err)
	}
	n := (min(pages[0].Payload.Total, maxStats) + page - 1) / page
	if err := Each(max(n-1, 0), func(i int) error { return read(i + 1) }); err != nil {
		return nil, time.Time{}, err
	}
	var out []Plays
	for _, p := range pages {
		for _, a := range p.Payload.Artists {
			out = append(out, Plays{ID: a.ID, Name: music.Printable(a.Name), Count: a.Count})
		}
	}
	return out, time.Unix(pages[0].Payload.To, 0), nil
}

// Similar is an artist that is played by the same people as another.
type Similar struct {
	ID, Name string
	Score    float64
}

// Similar returns the artists similar to one, best first.
func (c *Client) Similar(ctx context.Context, artistID string) ([]Similar, error) {
	var r []struct {
		ID    string  `json:"artist_mbid"`
		Name  string  `json:"name"`
		Score float64 `json:"score"`
	}
	err := c.post(ctx, c.labs+"/similar-artists/json", []map[string]any{{"artist_mbids": []string{artistID}, "algorithm": algorithm}}, &r)
	var out []Similar
	for _, s := range r {
		if s.ID != artistID {
			out = append(out, Similar{ID: s.ID, Name: music.Printable(s.Name), Score: s.Score})
		}
	}
	return out, err
}

// Listeners returns how many people on ListenBrainz have played each artist.
func (c *Client) Listeners(ctx context.Context, artistIDs []string) (map[string]int, error) {
	out := map[string]int{}
	var mu sync.Mutex
	parts := split(artistIDs, perPost)
	return out, Each(len(parts), func(i int) error {
		var r []struct {
			ID    string `json:"artist_mbid"`
			Users *int   `json:"total_user_count"`
		}
		if err := c.post(ctx, c.api+"/1/popularity/artist", map[string]any{"artist_mbids": parts[i]}, &r); err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for _, a := range r {
			if a.Users != nil {
				out[a.ID] = *a.Users
			}
		}
		return nil
	})
}

// About is what is known about an artist.
type About struct {
	Genres []string
	Qobuz  string // the artist's page there, or empty
}

// About returns genres and links of artists.
func (c *Client) About(ctx context.Context, artistIDs []string) (map[string]About, error) {
	out := map[string]About{}
	var mu sync.Mutex
	parts := split(artistIDs, perGet)
	return out, Each(len(parts), func(i int) error {
		var r []struct {
			ID    string            `json:"artist_mbid"`
			Links map[string]string `json:"rels"`
			Tags  struct {
				Artist []struct {
					Tag   string `json:"tag"`
					Genre string `json:"genre_mbid"`
				} `json:"artist"`
			} `json:"tag"`
		}
		q := url.Values{"artist_mbids": {strings.Join(parts[i], ",")}, "inc": {"tag"}}
		if err := c.get(ctx, c.api+"/1/metadata/artist/?"+q.Encode(), &r); err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for _, a := range r {
			var x About
			for _, t := range a.Tags.Artist {
				if t.Genre != "" { // other tags may be anything
					x.Genres = append(x.Genres, music.Printable(t.Tag))
				}
			}
			for _, l := range a.Links {
				if u, err := url.Parse(l); err == nil && u.Scheme == "https" && u.Host == "www.qobuz.com" {
					x.Qobuz = u.String()
				}
			}
			out[a.ID] = x
		}
		return nil
	})
}

// Track is a recording by an artist.
type Track struct {
	ID, Title, Album string
	Year             int // the earliest known; 0 when unknown
	Plays            int // by everybody on ListenBrainz
	Seconds          int `json:",omitempty"` // 0 when unknown
}

// Tracks returns some of the most played tracks of an artist, the most
// played first.
func (c *Client) Tracks(ctx context.Context, artistID string) ([]Track, error) {
	const enough = 10
	type found struct {
		ID    string `json:"recording_mbid"`
		Plays int    `json:"total_listen_count"`
	}
	var some []found
	for _, from := range []string{"80", "0"} { // the top fifth, or any
		r := map[string][]found{}
		q := url.Values{"mode": {"easy"}, "max_similar_artists": {"0"}, "max_recordings_per_artist": {"30"}, "pop_begin": {from}, "pop_end": {"100"}}
		if err := c.get(ctx, c.api+"/1/lb-radio/artist/"+url.PathEscape(artistID)+"?"+q.Encode(), &r); err != nil {
			return nil, err
		}
		if some = r[artistID]; len(some) > 0 {
			break
		}
	}
	if len(some) == 0 {
		return nil, nil
	}
	slices.SortFunc(some, func(a, b found) int { return cmp.Or(cmp.Compare(b.Plays, a.Plays), strings.Compare(a.ID, b.ID)) })
	some = some[:min(enough, len(some))]
	ids := make([]string, len(some))
	for i, s := range some {
		ids[i] = s.ID
	}
	var about map[string]struct {
		Recording struct {
			Name  string `json:"name"`
			First string `json:"first_release_date"` // 1970, or with month and day
			MS    int    `json:"length"`
		} `json:"recording"`
		Release struct {
			Name string `json:"name"`
			Year int    `json:"year"`
		} `json:"release"`
	}
	q := url.Values{"recording_mbids": {strings.Join(ids, ",")}, "inc": {"release"}}
	if err := c.get(ctx, c.api+"/1/metadata/recording/?"+q.Encode(), &about); err != nil {
		return nil, err
	}
	var out []Track
	for _, s := range some {
		if a := about[s.ID]; a.Recording.Name != "" {
			year, _ := strconv.Atoi(strings.SplitN(a.Recording.First, "-", 2)[0])
			if y := a.Release.Year; y > 0 && (year == 0 || y < year) { // either may be a later edition's
				year = y
			}
			out = append(out, Track{ID: s.ID, Title: music.Printable(a.Recording.Name), Album: music.Printable(a.Release.Name),
				Year: year, Plays: s.Plays, Seconds: (max(a.Recording.MS, 0) + 500) / 1000})
		}
	}
	return out, nil
}

// Release is an album, EP or single with its date.
type Release struct {
	ID              string // of the release group: all editions together
	Title, Artist   string
	ArtistIDs       []string
	Date            string // 2026-12-27
	Kind, Secondary string // such as "Album" and "Live"
}

// Releases returns everything released from one day to another, both
// included.
func (c *Client) Releases(ctx context.Context, from, to time.Time) ([]Release, error) {
	const step = 30 // days in one request; more take long to answer
	var ends []time.Time
	for d := to; !d.Before(from); d = d.AddDate(0, 0, -step) {
		ends = append(ends, d)
	}
	parts := make([][]Release, len(ends))
	err := Each(len(ends), func(i int) error {
		var r struct {
			Payload struct {
				Releases []struct {
					Group     string   `json:"release_group_mbid"`
					ID        string   `json:"release_mbid"`
					Title     string   `json:"release_name"`
					Artist    string   `json:"artist_credit_name"`
					ArtistIDs []string `json:"artist_mbids"`
					Date      string   `json:"release_date"`
					Kind      string   `json:"release_group_primary_type"`
					Secondary string   `json:"release_group_secondary_type"`
				} `json:"releases"`
			} `json:"payload"`
		}
		q := url.Values{"release_date": {ends[i].Format(time.DateOnly)}, "days": {strconv.Itoa(step)}, "past": {"true"}, "future": {"false"}}
		if err := c.get(ctx, c.api+"/1/explore/fresh-releases/?"+q.Encode(), &r); err != nil {
			return err
		}
		for _, x := range r.Payload.Releases {
			id := x.Group
			if id == "" {
				id = x.ID
			}
			parts[i] = append(parts[i], Release{ID: id, Title: music.Printable(x.Title), Artist: music.Printable(x.Artist),
				ArtistIDs: x.ArtistIDs, Date: x.Date, Kind: x.Kind, Secondary: x.Secondary})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	first, last := from.Format(time.DateOnly), to.Format(time.DateOnly)
	seen := map[string]bool{}
	var out []Release
	for _, p := range parts {
		for _, r := range p {
			if r.Date >= first && r.Date <= last && !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
	}
	return out, nil
}

// Each calls f for 0 to n-1, several at once, and returns the first error.
// After an error it starts no more.
func Each(n int, f func(int) error) error {
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		next  int
	)
	for range min(n, atOnce) {
		wg.Go(func() {
			for {
				mu.Lock()
				i := next
				next++
				stop := i >= n || first != nil
				mu.Unlock()
				if stop {
					return
				}
				if err := f(i); err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return first
}

func split(s []string, n int) [][]string {
	var out [][]string
	for len(s) > n {
		out, s = append(out, s[:n]), s[n:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return out
}

type statusError int

func (e statusError) Error() string {
	return fmt.Sprintf("ListenBrainz answered %d %s", int(e), http.StatusText(int(e)))
}

func noUser(err error) error {
	if errors.Is(err, statusError(http.StatusNotFound)) {
		return ErrNoUser
	}
	return err
}

func (c *Client) get(ctx context.Context, address string, into any) error {
	return c.do(ctx, http.MethodGet, address, nil, into)
}

func (c *Client) post(ctx context.Context, address string, body, into any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPost, address, b, into)
}

// do sends a request, and again if the server is busy.
func (c *Client) do(ctx context.Context, method, address string, body []byte, into any) error {
	for try := 1; ; try++ {
		wait, err := c.once(ctx, method, address, body, into)
		if err == nil || wait == 0 || try == tries || try == 2 && errors.Is(err, errDown) {
			return err
		}
		c.hold(wait)
	}
}

// once returns how long to wait if trying again makes sense.
func (c *Client) once(ctx context.Context, method, address string, body []byte, into any) (time.Duration, error) {
	c.slots <- struct{}{}
	defer func() { <-c.slots }()
	if err := c.turn(ctx); err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", c.agent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the address, which has the user name
		}
		return c.pause, fmt.Errorf("%w: %w", errDown, err)
	}
	defer resp.Body.Close()
	if left, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining")); err == nil && left <= reserve {
		if d, ok := reset(resp.Header); ok {
			c.hold(d)
		}
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent: // nothing counted yet
		return 0, nil
	case http.StatusTooManyRequests:
		wait := c.pause
		if d, ok := reset(resp.Header); ok {
			wait = d
		}
		c.hold(wait) // also after the last try
		return wait, statusError(resp.StatusCode)
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return c.pause, statusError(resp.StatusCode)
	default:
		return 0, statusError(resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(into); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return c.pause, errors.New("ListenBrainz's answer can't be read")
	}
	return 0, nil
}
