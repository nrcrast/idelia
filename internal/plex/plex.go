package plex

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonic"
)

const (
	timeout      = 30 * time.Second
	pageSize     = 1000 // albums listed at a time
	batch        = 200  // things asked for by number at a time
	atOnce       = 3    // requests; a server refuses many
	found        = 100  // tracks of a search
	foundArtists = 3    // whose tracks a search adds
	likely       = 0.5  // the score of an artist who was meant; Plex also guesses, with about 0.3
	maxBody      = 64 << 20
	maxWait      = 5 * time.Second // for a server that is busy
	tries        = 3

	// reference is the loudness, in LUFS, that ReplayGain values lead to.
	reference = -18

	statusEnded = 498 // Plex's for access that has ended

	albumType = "9"
	whole     = "com.plexapp.plugins.library"
)

// client follows no redirects, as they could lead to somebody who mustn't get
// the access.
var client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Client is the music on one server. It is safe for concurrent use, and a
// music.Library.
type Client struct {
	name   string
	base   string
	access *Access
	folder string // the name of one of the server's libraries; empty for all with music
}

var _ music.Library = (*Client)(nil)

// CleanAddress returns the server's base address for what a user may type.
func CleanAddress(s string) (string, error) {
	base, err := subsonic.CleanAddress(s)
	if err != nil {
		return "", err
	}
	base = strings.TrimSuffix(strings.TrimSuffix(base, "/index.html"), "/web")
	if u, err := url.Parse(base); err == nil && u.Port() == "" && !strings.Contains(s, "://") {
		u.Host += ":32400" // as nobody else is meant
		base = u.String()
	}
	return base, nil
}

// New returns a client for the server at address. name is what the user calls
// the library.
func New(name, address string, access *Access) (*Client, error) {
	base, err := CleanAddress(address)
	if err != nil {
		return nil, err
	}
	return &Client{name: name, base: base, access: access}, nil
}

// In returns a client for only one of the server's libraries.
func (c *Client) In(folder string) *Client {
	return &Client{name: c.name, base: c.base, access: c.access, folder: folder}
}

// Is returns the ID of the server at an address. It is asked without access,
// so that nobody else gets it.
func Is(ctx context.Context, address string) (string, error) {
	base, err := CleanAddress(address)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/identity", nil)
	if err != nil {
		return "", errors.New("the server's address can't be used")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", withoutAddress("the server", err)
	}
	defer resp.Body.Close()
	var b struct {
		Container struct {
			ID string `json:"machineIdentifier"`
		} `json:"MediaContainer"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&b) != nil || b.Container.ID == "" {
		return "", errors.New("that address doesn't answer like a Plex server")
	}
	return b.Container.ID, nil
}

// Forget deletes the access from this computer, when the library is removed.
// Another library with the same one gets it again.
func (c *Client) Forget() { c.access.Forget() }

// Name returns the library's name.
func (c *Client) Name() string { return c.name }

// Local reports that the music is elsewhere.
func (c *Client) Local() bool { return false }

// Check returns why the server can't be used, or nil.
func (c *Client) Check(ctx context.Context) error {
	_, err := c.Folders(ctx)
	if err == nil || errors.Is(err, music.ErrRefused) {
		return err
	}
	return music.Unreachable(err.Error())
}

// Folders returns the names of the server's libraries with music.
func (c *Client) Folders(ctx context.Context) ([]string, error) {
	r, err := c.get(ctx, "/library/sections/all", nil)
	var out []string
	for _, d := range r.Directory {
		if d.Type == "artist" {
			out = append(out, music.Printable(d.Title))
		}
	}
	return out, err
}

// sections returns the keys of the server's libraries that are meant.
func (c *Client) sections(ctx context.Context) ([]string, error) {
	r, err := c.get(ctx, "/library/sections/all", nil)
	if err != nil {
		return nil, err
	}
	var keys, names []string
	for _, d := range r.Directory {
		if d.Type != "artist" {
			continue
		}
		names = append(names, music.Printable(d.Title))
		if c.folder == "" || d.Title == c.folder {
			keys = append(keys, url.PathEscape(d.Key))
		}
	}
	switch {
	case len(names) == 0:
		return nil, errors.New("the server has no library with music")
	case len(keys) == 0:
		return nil, fmt.Errorf("the server has no library %q; it has: %s", c.folder, strings.Join(names, ", "))
	}
	return keys, nil
}

// Albums reads all albums, and shows them page by page. A list doesn't say how
// many tracks an album has, so each is asked for by its number.
func (c *Client) Albums(ctx context.Context, show func([]music.Album)) error {
	keys, err := c.sections(ctx)
	if err != nil {
		return err
	}
	all := []music.Album{}
	for _, k := range keys {
		for from := 0; ; {
			r, err := c.page(ctx, "/library/sections/"+k+"/all", url.Values{"type": {albumType}, "sort": {"artist.titleSort,album.titleSort"},
				"excludeElements": {"Genre,Guid,Image,UltraBlurColors"}, "excludeFields": {"summary"}}, from, pageSize)
			if err != nil {
				return err
			}
			ms, err := c.full(ctx, numbers(r.Metadata))
			if err != nil {
				return err
			}
			for _, m := range ms {
				all = append(all, m.album())
			}
			show(slices.Clip(all))
			from += len(r.Metadata)
			if len(r.Metadata) == 0 || from >= r.Total { // without a total, it was all at once
				break
			}
		}
	}
	show(slices.Clip(all))
	return ctx.Err()
}

func numbers(ms []metadata) []string {
	var out []string
	for _, m := range ms {
		if _, err := strconv.ParseUint(m.Key, 10, 64); err == nil {
			out = append(out, m.Key)
		}
	}
	return out
}

// full asks for things by their numbers, with all that the server knows, and
// returns them in the same order. What is gone is left out.
func (c *Client) full(ctx context.Context, keys []string) ([]metadata, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var failed error
	by := map[string]metadata{}
	var wg sync.WaitGroup
	free := make(chan struct{}, atOnce)
	for part := range slices.Chunk(keys, batch) {
		free <- struct{}{}
		wg.Go(func() {
			defer func() { <-free }()
			r, err := c.get(ctx, "/library/metadata/"+strings.Join(part, ","), nil)
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, errGone) {
				return
			}
			if err != nil {
				if failed == nil {
					failed = err
				}
				cancel()
				return
			}
			for _, m := range r.Metadata {
				by[m.Key] = m
			}
		})
	}
	wg.Wait()
	var out []metadata
	for _, k := range keys {
		if m, ok := by[k]; ok {
			out = append(out, m)
		}
	}
	return out, failed
}

// Tracks returns the tracks of an album, by disc and number.
func (c *Client) Tracks(ctx context.Context, albumID string) ([]music.Track, error) {
	id, err := number(albumID)
	if err != nil {
		return nil, err
	}
	r, err := c.get(ctx, "/library/metadata/"+id+"/children", nil)
	if err != nil {
		return nil, err
	}
	ts, err := c.tracks(ctx, r.Metadata) // the list has no loudness
	slices.SortStableFunc(ts, func(a, b music.Track) int {
		return cmp.Or(cmp.Compare(a.Disc, b.Disc), cmp.Compare(a.Number, b.Number))
	})
	return ts, err
}

func (c *Client) tracks(ctx context.Context, ms []metadata) ([]music.Track, error) {
	ms = slices.DeleteFunc(slices.Clone(ms), func(m metadata) bool { return m.Type != "track" })
	ms, err := c.full(ctx, numbers(ms))
	var out []music.Track
	for _, m := range ms {
		out = append(out, m.track(c.name))
	}
	return out, err
}

// Search returns tracks whose title matches a text, the best ones first, and
// then those of the artists whose name does: Plex's tracks match by title only.
func (c *Client) Search(ctx context.Context, text string) ([]music.Track, error) {
	keys, err := c.sections(ctx)
	if err != nil {
		return nil, err
	}
	var ms, artists []metadata
	for _, k := range keys {
		r, err := c.get(ctx, "/hubs/search", url.Values{"query": {text}, "sectionId": {k}, "limit": {strconv.Itoa(found)}})
		if err != nil {
			return nil, err
		}
		for _, h := range r.Hub {
			for _, m := range h.Metadata {
				if s := string(m.Section); s != "" && s != k {
					continue // sectionId only changes the order
				}
				switch h.Type {
				case "track":
					ms = append(ms, m)
				case "artist":
					if m.Score >= likely {
						artists = append(artists, m)
					}
				}
			}
		}
	}
	slices.SortStableFunc(artists, func(a, b metadata) int { return cmp.Compare(b.Score, a.Score) })
	for _, a := range artists[:min(len(artists), foundArtists)] {
		id, err := number(string(a.Key))
		if err != nil || len(ms) >= found {
			break
		}
		r, err := c.get(ctx, "/library/metadata/"+id+"/allLeaves", nil)
		if err != nil {
			return nil, err
		}
		ms = append(ms, r.Metadata...)
	}
	seen := map[string]bool{}
	ms = slices.DeleteFunc(ms, func(m metadata) bool {
		k := string(m.Key)
		defer func() { seen[k] = true }()
		return seen[k]
	})
	return c.tracks(ctx, ms[:min(len(ms), found)])
}

// Played counts a track as played. Plex takes the time of the call.
func (c *Client) Played(ctx context.Context, trackID string, _ time.Time) error {
	id, err := number(trackID)
	if err != nil {
		return err
	}
	_, err = c.call(ctx, http.MethodPut, "/:/scrobble", url.Values{"identifier": {whole}, "key": {id}}, nil)
	return err
}

// Playing tells the server that a track is playing now.
func (c *Client) Playing(ctx context.Context, trackID string) error {
	id, err := number(trackID)
	if err != nil {
		return err
	}
	_, err = c.call(ctx, http.MethodPost, "/:/timeline", url.Values{"ratingKey": {id}, "key": {"/library/metadata/" + id}, "state": {"playing"}, "time": {"0"}}, nil)
	return err
}

// LastPlayed returns when a track was last played, or zero if never.
func (c *Client) LastPlayed(ctx context.Context, trackID string) (time.Time, error) {
	m, err := c.one(ctx, trackID)
	return date(m.Viewed), err
}

func (c *Client) one(ctx context.Context, id string) (metadata, error) {
	id, err := number(id)
	if err != nil {
		return metadata{}, err
	}
	r, err := c.get(ctx, "/library/metadata/"+id, nil)
	if err == nil && len(r.Metadata) == 0 {
		err = errGone
	}
	if err != nil {
		return metadata{}, err
	}
	return r.Metadata[0], nil
}

// Source returns the address of the track's original file, with the access in
// it. Plex also lists files that are gone, so it looks for this one first.
func (c *Client) Source(t music.Track) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	m, err := c.one(ctx, t.ID)
	if err != nil {
		return "", err
	}
	part := m.part()
	if part == nil || !strings.HasPrefix(part.Key, "/library/parts/") {
		return "", errors.New("Plex has no file for it")
	}
	resp, err := c.ask(ctx, http.MethodGet, part.Key, nil, http.Header{"Range": {"bytes=0-0"}})
	if errors.Is(err, errGone) {
		return "", errors.New("its file is gone; let Plex scan the library")
	}
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	token, err := c.access.Token(ctx)
	if err != nil {
		return "", err
	}
	return c.base + part.Key + "?" + url.Values{"X-Plex-Token": {token}, "X-Plex-Client-Identifier": {c.access.account.Device.ID}}.Encode(), nil
}

// picture is the path of a cover. The server would fetch any other, too.
var picture = regexp.MustCompile(`^/library/metadata/\d+/(thumb|art)(/\d+)?$`)

// Cover returns the picture of a track's album.
func (c *Client) Cover(ctx context.Context, t music.Track) ([]byte, error) {
	if !picture.MatchString(t.Cover) {
		return nil, errors.New("the server has no cover")
	}
	const side = "1200"
	resp, err := c.ask(ctx, http.MethodGet, "/photo/:/transcode", url.Values{"url": {t.Cover}, "width": {side}, "height": {side}}, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, cover.MaxBytes+1))
	if err != nil {
		return nil, withoutAddress("the server", err)
	}
	if len(b) > cover.MaxBytes {
		return nil, errors.New("the cover is too large")
	}
	return b, nil
}

// number returns an ID that can be a part of an address.
func number(id string) (string, error) {
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return "", errGone
	}
	return id, nil
}

// errGone means that the server doesn't have what it was asked for.
var errGone = errors.New("the server doesn't have it any more")

func (c *Client) get(ctx context.Context, path string, q url.Values) (container, error) {
	return c.call(ctx, http.MethodGet, path, q, nil)
}

// page is get for a part of a long list.
func (c *Client) page(ctx context.Context, path string, q url.Values, from, size int) (container, error) {
	return c.call(ctx, http.MethodGet, path, q, http.Header{"X-Plex-Container-Start": {strconv.Itoa(from)}, "X-Plex-Container-Size": {strconv.Itoa(size)}})
}

func (c *Client) call(ctx context.Context, verb, path string, q url.Values, h http.Header) (container, error) {
	resp, err := c.ask(ctx, verb, path, q, h)
	if err != nil {
		return container{}, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return container{}, withoutAddress("the server", err)
	}
	var r struct {
		Container *container `json:"MediaContainer"`
	}
	if json.Unmarshal(b, &r) != nil || r.Container == nil {
		if verb != http.MethodGet {
			return container{}, nil // these may answer with nothing
		}
		return container{}, errors.New("that address doesn't answer like a Plex server")
	}
	return *r.Container, nil
}

// ask sends a request. If the access is refused, it is renewed once; a server
// that is busy is asked again. The errors never hold the access.
func (c *Client) ask(ctx context.Context, verb, path string, q url.Values, h http.Header) (*http.Response, error) {
	token, err := c.access.Token(ctx)
	if err != nil {
		return nil, err
	}
	address := c.base + path
	if len(q) > 0 {
		address += "?" + q.Encode()
	}
	renewed := false
	for try := 1; ; try++ {
		req, err := http.NewRequestWithContext(ctx, verb, address, nil)
		if err != nil {
			return nil, errors.New("the server's address can't be used")
		}
		for name, v := range h {
			req.Header[name] = v
		}
		about(req, c.access.account.Device.ID, token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, withoutAddress("the server", err)
		}
		switch resp.StatusCode {
		case http.StatusOK, http.StatusCreated, http.StatusNoContent, http.StatusPartialContent:
			return resp, nil
		}
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized, statusEnded:
			if renewed {
				return nil, ErrRefused
			}
			if token, err = c.access.Renew(ctx, token); err != nil {
				return nil, err
			}
			renewed = true
		case http.StatusForbidden:
			return nil, errors.New("Plex doesn't allow that for your user")
		case http.StatusNotFound, http.StatusGone:
			return nil, errGone
		case http.StatusServiceUnavailable, http.StatusTooManyRequests:
			if try >= tries {
				return nil, music.Unreachable("the Plex server is busy")
			}
			wait := 500 * time.Millisecond
			if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n > 0 {
				wait = time.Duration(n) * time.Second
			}
			if wait > maxWait {
				return nil, music.Unreachable("the Plex server is busy with itself")
			}
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		default:
			return nil, music.Unreachable("the server answered " + music.Printable(resp.Status))
		}
	}
}

func withoutAddress(who string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return music.Unreachable(who + " didn't answer in time")
		}
		err = ue.Err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return music.Unreachable("can't reach " + who + ": " + err.Error())
}
