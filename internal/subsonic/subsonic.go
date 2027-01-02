// Package subsonic is a client for servers with the Subsonic API, such as
// Navidrome.
package subsonic

import (
	"cmp"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	apiVersion = "1.16.1"
	pageSize   = 500 // the most the API allows
	maxBody    = 64 << 20
	timeout    = 30 * time.Second
)

// Credentials sign in to a server without holding the password. They still
// give access to the account's music, so treat them as a secret.
type Credentials struct {
	User  string
	Salt  string
	Token string // md5 of password and salt, as the API wants it
}

// NewCredentials makes credentials from a password.
func NewCredentials(user, password string) Credentials {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails
	salt := hex.EncodeToString(b)
	sum := md5.Sum([]byte(password + salt))
	return Credentials{User: user, Salt: salt, Token: hex.EncodeToString(sum[:])}
}

// ErrRefused means the server didn't accept the user name or password.
var ErrRefused = music.Refused("the server refused the user name or password")

// Client is one account on one server. It is safe for concurrent use, and a
// music.Library.
type Client struct {
	name string
	base string
	cred Credentials
	http *http.Client

	folder string // the name of one of the server's libraries; empty for all
	mu     sync.Mutex
	id     string // the folder's, once known
}

var _ music.Library = (*Client)(nil)

// New returns a client for the server at address, which CleanAddress must
// accept. name is what the user calls the library.
func New(name, address string, cred Credentials) (*Client, error) {
	base, err := CleanAddress(address)
	if err != nil {
		return nil, err
	}
	return &Client{name: name, base: base, cred: cred, http: &http.Client{Timeout: timeout}}, nil
}

// In returns a client for only one of the server's libraries.
func (c *Client) In(folder string) *Client {
	return &Client{name: c.name, base: c.base, cred: c.cred, http: c.http, folder: folder}
}

// list is get for methods whose answers can be limited to one of the server's
// libraries. A server ignores an ID that it doesn't have, so the name is
// checked first.
func (c *Client) list(ctx context.Context, method string, q url.Values) (response, error) {
	if c.folder == "" {
		return c.get(ctx, method, q)
	}
	c.mu.Lock()
	id := c.id
	c.mu.Unlock()
	if id == "" {
		r, err := c.get(ctx, "getMusicFolders", nil)
		if err != nil {
			return response{}, err
		}
		var names []string
		for _, f := range r.Folders.Folder {
			if f.Name == c.folder {
				id = strings.Trim(string(f.ID), `"`)
			}
			names = append(names, music.Printable(f.Name))
		}
		if id == "" {
			return response{}, fmt.Errorf("the server has no library %q for your user; it has: %s", c.folder, strings.Join(names, ", "))
		}
		c.mu.Lock()
		c.id = id
		c.mu.Unlock()
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("musicFolderId", id)
	return c.get(ctx, method, q)
}

// CleanAddress returns the server's base address for what a user may type:
// "nas:4533", or the address of Navidrome's web page.
func CleanAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("enter the server's address")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("that isn't a server address; it looks like https://music.example.com")
	}
	if u.User != nil {
		return "", errors.New("leave the user name and password out of the address")
	}
	p := strings.TrimRight(u.EscapedPath(), "/") // decoded, it could hide what is added to it
	p = strings.TrimSuffix(p, "/app")
	return u.Scheme + "://" + u.Host + p, nil
}

// Exposed reports whether signing in to address sends the credentials over
// the internet without encryption.
func Exposed(address string) bool {
	base, err := CleanAddress(address)
	if err != nil {
		return false
	}
	u, _ := url.Parse(base)
	if u.Scheme == "https" {
		return false
	}
	h := u.Hostname()
	if ip, err := netip.ParseAddr(h); err == nil {
		tailnet := netip.MustParsePrefix("100.64.0.0/10")
		return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !tailnet.Contains(ip)
	}
	for _, local := range []string{".local", ".lan", ".home", ".internal", ".home.arpa", ".localhost"} {
		if strings.HasSuffix(h, local) {
			return false
		}
	}
	return strings.Contains(h, ".")
}

// Name returns the library's name.
func (c *Client) Name() string { return c.name }

// Ping signs in and returns what kind of server it is, such as "navidrome".
func (c *Client) Ping(ctx context.Context) (kind string, err error) {
	r, err := c.get(ctx, "ping", nil)
	return music.Printable(r.Type), err
}

// Check returns why the server can't be used, or nil.
func (c *Client) Check(ctx context.Context) error {
	_, err := c.Ping(ctx)
	if err == nil || errors.Is(err, music.ErrRefused) {
		return err
	}
	return music.Unreachable(err.Error())
}

// Local reports that the music is elsewhere.
func (c *Client) Local() bool { return false }

// Albums reads all albums, and shows them page by page.
func (c *Client) Albums(ctx context.Context, show func([]music.Album)) error {
	var all []music.Album
	for offset := 0; ; offset += pageSize {
		r, err := c.list(ctx, "getAlbumList2", url.Values{
			"type": {"alphabeticalByArtist"}, "size": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}})
		if err != nil {
			return err
		}
		as := albums(r.AlbumList.Album)
		all = append(all, as...)
		show(slices.Clip(all))
		if len(as) < pageSize {
			break
		}
	}
	if as, ok := c.changed(ctx, all); ok {
		show(as)
	}
	return ctx.Err()
}

// changed fills in when albums changed. The API doesn't say, but Navidrome can
// be set to list albums as newest whose files changed last. An album listed
// before one that was added later must have changed after that. This is a
// guess at the date, but it is the server's order. Only the first page
// matters: nobody looks further back.
func (c *Client) changed(ctx context.Context, all []music.Album) ([]music.Album, bool) {
	r, err := c.list(ctx, "getAlbumList2", url.Values{"type": {"newest"}, "size": {strconv.Itoa(pageSize)}, "offset": {"0"}})
	if err != nil {
		return nil, false // the order by date is a little worse
	}
	at := map[string]time.Time{}
	var last time.Time
	for _, a := range slices.Backward(albums(r.AlbumList.Album)) {
		if a.Added.After(last) {
			last = a.Added
		} else if !last.IsZero() {
			last = last.Add(1)
		}
		at[a.ID] = last
	}
	all = slices.Clone(all)
	for i, a := range all {
		all[i].Changed = at[a.ID]
	}
	return all, true
}

// Tracks returns the tracks of an album, by disc and number.
func (c *Client) Tracks(ctx context.Context, albumID string) ([]music.Track, error) {
	r, err := c.get(ctx, "getAlbum", url.Values{"id": {albumID}})
	if err != nil {
		return nil, err
	}
	ts := c.tracks(r.Album.Song)
	for i := range ts {
		for _, d := range r.Album.Discs {
			if d.Disc == max(ts[i].Disc, 1) {
				ts[i].DiscTitle = strings.TrimSpace(music.Printable(d.Title))
			}
		}
	}
	return ts, nil
}

// Search returns tracks that match a text.
func (c *Client) Search(ctx context.Context, text string) ([]music.Track, error) {
	r, err := c.list(ctx, "search3", url.Values{"query": {text}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {"100"}})
	return c.tracks(r.SearchResult.Song), err
}

// Random returns up to n tracks chosen by chance.
func (c *Client) Random(ctx context.Context, n int) ([]music.Track, error) {
	r, err := c.list(ctx, "getRandomSongs", url.Values{"size": {strconv.Itoa(min(n, pageSize))}})
	return c.tracks(r.Random.Song), err
}

// ArtistIDs returns the IDs of the artists with albums, by their names as
// music.Fold gives them. If several have the same, such as "R.E.M." and "REM",
// it is the one with the most albums.
func (c *Client) ArtistIDs(ctx context.Context) (map[string]string, error) {
	r, err := c.list(ctx, "getArtists", nil)
	if err != nil {
		return nil, err
	}
	out, most := map[string]string{}, map[string]int{}
	for _, i := range r.Artists.Index {
		for _, a := range i.Artist {
			if k := music.Fold(a.Name); out[k] == "" || a.Albums > most[k] {
				out[k], most[k] = a.ID, a.Albums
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
	r, err := c.get(ctx, "getArtistInfo2", url.Values{"id": {artistID}, "count": {"30"}, "includeNotPresent": {"true"}})
	if err != nil {
		return "", nil, err
	}
	var out []string
	for _, a := range r.ArtistInfo.Similar {
		out = append(out, music.Printable(a.Name))
	}
	return r.ArtistInfo.ID, out, nil
}

// Playing tells the server that a track is playing now.
func (c *Client) Playing(ctx context.Context, trackID string) error {
	return c.scrobble(ctx, url.Values{"id": {trackID}, "submission": {"false"}})
}

// Played counts a track as played at a time.
func (c *Client) Played(ctx context.Context, trackID string, at time.Time) error {
	return c.scrobble(ctx, url.Values{"id": {trackID}, "submission": {"true"}, "time": {strconv.FormatInt(at.UnixMilli(), 10)}})
}

// LastPlayed returns when a track was last played, or zero if never or
// unknown.
func (c *Client) LastPlayed(ctx context.Context, trackID string) (time.Time, error) {
	r, err := c.get(ctx, "getSong", url.Values{"id": {trackID}})
	if err != nil {
		return time.Time{}, err
	}
	at, _ := time.Parse(time.RFC3339, r.Song.Played)
	return at, nil
}

func (c *Client) scrobble(ctx context.Context, q url.Values) error {
	_, err := c.get(ctx, "scrobble", q)
	return err
}

// Source returns the address of the track's original file. It holds the
// credentials.
func (c *Client) Source(t music.Track) (string, error) {
	return c.address("stream", url.Values{"id": {t.ID}, "format": {"raw"}}), nil
}

// Lyrics returns the words of a track, or nil if the server has none.
func (c *Client) Lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error) {
	r, err := c.get(ctx, "getLyricsBySongId", url.Values{"id": {t.ID}})
	if errors.As(err, new(missing)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var best *lyrics.Lyrics
	for _, x := range r.Lyrics.Structured {
		var lines []lyrics.Line
		for _, l := range x.Line {
			lines = append(lines, lyrics.Line{At: time.Duration(l.Start-x.Offset) * time.Millisecond, Text: strings.TrimSpace(music.Printable(l.Value))})
		}
		if l := lyrics.New(x.Synced, lines); l != nil && (best == nil || l.Timed && !best.Timed) {
			best = l
		}
	}
	return best, nil
}

// missing is the error of a server that doesn't know what it is asked for.
type missing struct{ error }

func (m missing) Unwrap() error { return m.error }

// coverSide is how large covers are asked for, in pixels. A page shows them as
// they are, on screens with small pixels too.
var coverSide = map[bool]string{false: "640", true: "1200"}[runtime.GOOS == "js"]

// Cover returns the picture of a track's album.
func (c *Client) Cover(ctx context.Context, t music.Track) ([]byte, error) {
	id := cmp.Or(t.Cover, t.AlbumID, t.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address("getCoverArt", url.Values{"id": {id}, "size": {coverSide}}), nil)
	if err != nil {
		return nil, errors.New("the server's address can't be used")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, withoutAddress(err)
	}
	defer resp.Body.Close()
	// Errors come as text, with the status of a success.
	if kind := resp.Header.Get("Content-Type"); resp.StatusCode != http.StatusOK || strings.Contains(kind, "json") || strings.Contains(kind, "xml") {
		return nil, errors.New("the server has no cover")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, cover.MaxBytes+1))
	if err != nil {
		return nil, withoutAddress(err)
	}
	if len(b) > cover.MaxBytes {
		return nil, errors.New("the cover is too large")
	}
	return b, nil
}

func (c *Client) address(method string, q url.Values) string {
	return c.base + "/rest/" + method + ".view?" + c.signed(q)
}

// signed returns the parameters with the credentials.
func (c *Client) signed(q url.Values) string {
	v := url.Values{"u": {c.cred.User}, "s": {c.cred.Salt}, "t": {c.cred.Token}, "v": {apiVersion}, "c": {"idelia"}, "f": {"json"}}
	for k, x := range q {
		v[k] = x
	}
	return v.Encode()
}

// The parts of the API's answers idelia uses.
type (
	response struct {
		Status string `json:"status"`
		Type   string `json:"type"`
		Error  struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		AlbumList struct {
			Album []albumJSON `json:"album"`
		} `json:"albumList2"`
		Album struct {
			Song  []songJSON `json:"song"`
			Discs []struct {
				Disc  int    `json:"disc"`
				Title string `json:"title"`
			} `json:"discTitles"` // OpenSubsonic
		} `json:"album"`
		Song struct {
			Played string `json:"played"`
		} `json:"song"`
		Lyrics struct {
			Structured []struct {
				Synced bool  `json:"synced"`
				Offset int64 `json:"offset"`
				Line   []struct {
					Start int64  `json:"start"`
					Value string `json:"value"`
				} `json:"line"`
			} `json:"structuredLyrics"`
		} `json:"lyricsList"` // OpenSubsonic
		SearchResult struct {
			Song []songJSON `json:"song"`
		} `json:"searchResult3"`
		Scan      scanJSON `json:"scanStatus"`
		Playlists struct {
			Playlist []playlistJSON `json:"playlist"`
		} `json:"playlists"`
		Playlist playlistJSON `json:"playlist"`
		Random   struct {
			Song []songJSON `json:"song"`
		} `json:"randomSongs"`
		Folders struct {
			Folder []struct {
				ID   json.RawMessage `json:"id"` // a number, or a text
				Name string          `json:"name"`
			} `json:"musicFolder"`
		} `json:"musicFolders"`
		Artists struct {
			Index []struct {
				Artist []artistJSON `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
		ArtistInfo struct {
			ID      string       `json:"musicBrainzId"`
			Similar []artistJSON `json:"similarArtist"`
		} `json:"artistInfo2"`
	}
	artistJSON struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Albums int    `json:"albumCount"`
	}
	albumJSON struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Artist string `json:"artist"`
		Year   int    `json:"year"`
		Genre  string `json:"genre"`
		Genres []struct {
			Name string `json:"name"`
		} `json:"genres"` // all of them, where the server knows more than one
		SongCount int    `json:"songCount"`
		Duration  int    `json:"duration"`
		Created   string `json:"created"`
		PlayCount int    `json:"playCount"`
		Played    string `json:"played"`
	}
	songJSON struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Artist   string `json:"artist"`
		Album    string `json:"album"`
		AlbumID  string `json:"albumId"`
		Track    int    `json:"track"`
		Disc     int    `json:"discNumber"`
		Duration int    `json:"duration"`
		Suffix   string `json:"suffix"`
		BitRate  int    `json:"bitRate"`
		Cover    string `json:"coverArt"`
		Gain     struct {
			Track     *float64 `json:"trackGain"`
			TrackPeak float64  `json:"trackPeak"`
			Album     *float64 `json:"albumGain"`
			AlbumPeak float64  `json:"albumPeak"`
		} `json:"replayGain"` // OpenSubsonic
	}
)

func albums(js []albumJSON) []music.Album {
	out := make([]music.Album, len(js))
	for i, a := range js {
		added, _ := time.Parse(time.RFC3339, a.Created) // zero if it isn't there
		played, _ := time.Parse(time.RFC3339, a.Played)
		var genres []string
		for _, g := range a.Genres {
			genres = append(genres, g.Name)
		}
		if len(genres) == 0 && a.Genre != "" {
			genres = []string{a.Genre}
		}
		out[i] = music.Album{ID: a.ID, Genres: genres, Title: music.Printable(a.Name), Artist: music.Printable(a.Artist),
			Year: a.Year, Tracks: a.SongCount, Length: time.Duration(a.Duration) * time.Second, Added: added, Plays: a.PlayCount, Played: played}
	}
	return out
}

func (c *Client) tracks(js []songJSON) []music.Track {
	out := make([]music.Track, len(js))
	for i, s := range js {
		out[i] = music.Track{ID: s.ID, Title: music.Printable(s.Title), Artist: music.Printable(s.Artist),
			Album: music.Printable(s.Album), AlbumID: s.AlbumID, Disc: s.Disc, Number: s.Track, Length: time.Duration(s.Duration) * time.Second,
			Library: c.name, Format: strings.ToUpper(music.Printable(s.Suffix)), Lossless: lossless(s.Suffix, s.BitRate), Cover: s.Cover,
			TrackGain: gain(s.Gain.Track, s.Gain.TrackPeak), AlbumGain: gain(s.Gain.Album, s.Gain.AlbumPeak)}
	}
	return out
}

// gain returns a ReplayGain value, or nil if the file has none. Navidrome says
// 0 dB with a peak of 1 then.
func gain(db *float64, peak float64) *music.Gain {
	if db == nil || *db == 0 && peak == 1 {
		return nil
	}
	return &music.Gain{DB: *db, Peak: peak}
}

// lossless reports whether a file keeps the whole sound. The API doesn't say
// what is in an M4A file; only lossless ones have such a high rate.
func lossless(suffix string, kbps int) bool {
	switch strings.ToLower(suffix) {
	case "flac", "wav", "aiff", "aif", "ape", "wv", "wavpack", "alac", "dsf", "dff", "tta":
		return true
	case "m4a", "mp4":
		return kbps > 512
	}
	return false
}

// get calls an API method. Its errors never hold the address, which has the
// credentials in it.
func (c *Client) get(ctx context.Context, method string, q url.Values) (response, error) {
	req, err := c.Request(ctx, http.MethodGet, method, q)
	if err != nil {
		return response{}, err
	}
	return c.do(ctx, req)
}

// post is get for changes and for parameters that are too long for an
// address.
func (c *Client) post(ctx context.Context, method string, q url.Values) (response, error) {
	req, err := c.Request(ctx, http.MethodPost, method, q)
	if err != nil {
		return response{}, err
	}
	return c.do(ctx, req)
}

// Request returns the HTTP request for a call. With POST, the parameters and
// the credentials are in the body.
func (c *Client) Request(ctx context.Context, verb, call string, q url.Values) (req *http.Request, err error) {
	if verb == http.MethodPost {
		req, err = http.NewRequestWithContext(ctx, verb, c.base+"/rest/"+call+".view", strings.NewReader(c.signed(q)))
	} else {
		req, err = http.NewRequestWithContext(ctx, verb, c.address(call, q), nil)
	}
	if err != nil {
		return nil, errors.New("the server's address can't be used")
	}
	if verb == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req, nil
}

func (c *Client) do(ctx context.Context, req *http.Request) (response, error) {
	var none response
	resp, err := c.http.Do(req)
	if err != nil {
		return none, withoutAddress(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return none, ErrRefused
	}
	if resp.StatusCode != http.StatusOK {
		err := music.Unreachable("the server answered " + music.Printable(resp.Status))
		switch resp.StatusCode {
		case http.StatusNotFound, http.StatusGone, http.StatusNotImplemented:
			err = missing{err}
		}
		return none, err
	}
	var body struct {
		Response *response `json:"subsonic-response"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil || body.Response == nil {
		if ctx.Err() != nil {
			return none, ctx.Err()
		}
		return none, errors.New("that address doesn't answer like a Subsonic server")
	}
	r := *body.Response
	if r.Status == "ok" {
		return r, nil
	}
	switch r.Error.Code {
	case 40, 41, 44: // wrong password, tokens not supported, bad key
		return none, ErrRefused
	case 50:
		return none, errors.New("the server doesn't allow that for your user")
	}
	return none, fmt.Errorf("the server said: %s", music.Printable(r.Error.Message))
}

func withoutAddress(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return music.Unreachable("the server didn't answer in time")
		}
		err = ue.Err
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return music.Unreachable("can't reach the server: " + err.Error())
}
