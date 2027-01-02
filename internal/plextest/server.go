// Package plextest is a fake Plex Media Server, and a fake plex.tv, for tests.
// It answers only the calls that Plex documents, in the shape of the real
// answers. Its music is silence.
package plextest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	mixed "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

// ID is the server's.
const ID = "0123456789abcdef0123456789abcdef01234567"

// Code is what the user has to type.
const Code = "AB12"

// Album is an album on the server, as a Subsonic server would have it. Only
// some of it is used. Loud has the loudness of its tracks.
type Album struct {
	subsonictest.Album
	Loud []float64
}

// Key returns the number of album i, counted from 0, and TrackKey that of its
// track n, counted from 1.
func Key(i int) string         { return strconv.Itoa((i + 1) * 1000) }
func TrackKey(i, n int) string { return strconv.Itoa((i+1)*1000 + n) }

// ArtistKey returns the number of the artist of album i.
func ArtistKey(i int) string { return strconv.Itoa(artists + i) }

const artists = 900_000_000

// Playlist is a list of tracks by their numbers.
type Playlist struct {
	ID, Name string
	Smart    bool
	Tracks   []string
	items    []int // the number of each track in this list
}

// Server is both fakes at one address.
type Server struct {
	*httptest.Server
	t        testing.TB
	mu       sync.Mutex
	albums   []Album
	sections []string // the names of the libraries; their keys count from 3
	length   time.Duration
	now      func() time.Time
	typed    bool // the code
	left     time.Duration
	devices  map[string]ed25519.PublicKey
	pinned   map[string]ed25519.PublicKey // not yet let in
	nonces   map[string]bool
	tokens   map[string]time.Time // for plex.tv, and when they end
	access   map[string]string    // of devices, to the music
	renewed  int
	down     bool // the music
	away     bool // plex.tv
	busy     int  // answers that are 503
	wait     string
	gone     map[string]bool
	counts   map[string]int
	calls    []string
	hosts    []map[string]any
	similar  map[string][]string
	wordless bool // lyrics are listed, but can't be loaded
	lists    []*Playlist
	last     int // the last number given to a list or an item
	scans    int
	busyScan int // answers until the scan is over
	most     int // requests at once
	running  int
}

// New starts a server with albums whose tracks last length each.
func New(t testing.TB, length time.Duration, albums ...Album) *Server {
	s := &Server{t: t, albums: albums, length: length, now: time.Now, left: 15 * time.Minute, devices: map[string]ed25519.PublicKey{}, pinned: map[string]ed25519.PublicKey{},
		nonces: map[string]bool{}, tokens: map[string]time.Time{}, access: map[string]string{}, gone: map[string]bool{}, counts: map[string]int{}, similar: map[string][]string{}, last: 800_000_000}
	s.sections = []string{"Music"}
	for _, a := range albums {
		if a.Folder != "" && !slices.Contains(s.sections, a.Folder) {
			s.sections = append(s.sections, a.Folder)
		}
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	s.hosts = []map[string]any{s.Host("Attic", ID, true)}
	t.Cleanup(s.Close)
	return s
}

// Host is an entry of plex.tv's list: a server at this address.
func (s *Server) Host(name, id string, owned bool) map[string]any {
	return map[string]any{"name": name, "clientIdentifier": id, "provides": "server", "owned": owned, "connections": []map[string]any{
		{"uri": "https://relay.invalid", "protocol": "https", "local": false, "relay": true},
		{"uri": "https://away.invalid", "protocol": "https", "local": false, "relay": false},
		{"uri": s.URL, "protocol": "http", "local": true, "relay": false}}}
}

func (s *Server) do(f func()) { s.mu.Lock(); defer s.mu.Unlock(); f() }

// SetHosts replaces plex.tv's list of servers.
func (s *Server) SetHosts(hs ...map[string]any) { s.do(func() { s.hosts = hs }) }

// Type lets the device in that has shown the code.
func (s *Server) Type() { s.do(func() { s.typed = true }) }

// SetLeft sets how long a code works.
func (s *Server) SetLeft(d time.Duration) { s.do(func() { s.left = d }) }

// SetNow sets the clock.
func (s *Server) SetNow(now func() time.Time) { s.do(func() { s.now = now }) }

// SetDown makes the music go away, or come back, and SetAway plex.tv.
func (s *Server) SetDown(v bool) { s.do(func() { s.down = v }) }
func (s *Server) SetAway(v bool) { s.do(func() { s.away = v }) }

// SetBusy makes the server answer so many times that it is busy, and how many
// seconds to wait.
func (s *Server) SetBusy(times int, wait string) { s.do(func() { s.busy, s.wait = times, wait }) }

// Forget takes the access of all devices back.
func (s *Server) Forget() {
	s.do(func() { clear(s.devices); clear(s.tokens); clear(s.access) })
}

// Revoke ends the access to the music, while the devices can get new one.
func (s *Server) Revoke() { s.do(func() { clear(s.access) }) }

// Lose makes a track's file go away.
func (s *Server) Lose(key string) { s.do(func() { s.gone[key] = true }) }

// SetSimilar sets the artists similar to one.
func (s *Server) SetSimilar(artist string, similar ...string) {
	s.do(func() { s.similar[artist] = similar })
}

// SetWordless makes lyrics impossible to load, though they are still listed.
func (s *Server) SetWordless(v bool) { s.do(func() { s.wordless = v }) }

// SetPlaylists replaces all playlists.
func (s *Server) SetPlaylists(ps ...Playlist) {
	s.do(func() {
		s.lists = nil
		for _, p := range ps {
			p.items = nil
			for range p.Tracks {
				s.last++
				p.items = append(p.items, s.last)
			}
			s.lists = append(s.lists, &p)
		}
	})
}

// Playlist returns the name of a playlist and its tracks, or nil. The ID may
// also be its name.
func (s *Server) Playlist(id string) (out []string) {
	s.do(func() {
		for _, p := range s.lists {
			if p.ID == id || p.Name == id {
				out = append([]string{p.Name}, p.Tracks...)
			}
		}
	})
	return out
}

// Add adds an album, which shows after the next scan as on any server.
func (s *Server) Add(a Album) { s.do(func() { s.albums = append(s.albums, a) }) }

// Scanned says that a scan is over.
func (s *Server) Scanned() { s.do(func() { s.scans++ }) }

// Count returns how often a track was counted as played.
func (s *Server) Count(key string) (n int) { s.do(func() { n = s.counts[key] }); return n }

// Renewed returns how often access was renewed.
func (s *Server) Renewed() (n int) { s.do(func() { n = s.renewed }); return n }

// Most returns how many requests there were at once.
func (s *Server) Most() (n int) { s.do(func() { n = s.most }); return n }

// Calls returns the calls so far that begin with a verb and path.
func (s *Server) Calls(start string) (out []string) {
	s.do(func() {
		for _, c := range s.calls {
			if strings.HasPrefix(c, start) {
				out = append(out, c)
			}
		}
	})
	return out
}

// Enter lets a device with a key in, without a code.
func (s *Server) Enter(id, seed string) {
	b, err := base64.RawURLEncoding.DecodeString(seed)
	if err != nil {
		s.t.Fatal(err)
	}
	s.do(func() { s.devices[id] = ed25519.NewKeyFromSeed(b).Public().(ed25519.PublicKey) })
}

func (s *Server) token() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	end := s.now().Add(7 * 24 * time.Hour)
	enc := base64.RawURLEncoding
	t := enc.EncodeToString([]byte(`{"alg":"EdDSA"}`)) + "." + enc.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, end.Unix())) + "." + enc.EncodeToString(b)
	s.tokens[t] = end
	return t
}

// claims checks a signature, and returns what was signed.
func (s *Server) claims(jwt, device string, key ed25519.PublicKey) (map[string]any, bool) {
	p := strings.Split(jwt, ".")
	if len(p) != 3 || key == nil {
		return nil, false
	}
	sig, _ := base64.RawURLEncoding.DecodeString(p[2])
	var head, c map[string]any
	for i, into := range []*map[string]any{&head, &c} {
		b, err := base64.RawURLEncoding.DecodeString(p[i])
		if err != nil || json.Unmarshal(b, into) != nil {
			return nil, false
		}
	}
	exp, _ := c["exp"].(float64)
	return c, ed25519.Verify(key, []byte(p[0]+"."+p[1]), sig) && head["alg"] == "EdDSA" && head["kid"] != "" && c["aud"] == "plex.tv" && c["iss"] == device && float64(s.now().Unix()) < exp
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

var (
	pinPath      = regexp.MustCompile(`^/api/v2/pins/(\d+)$`)
	allPath      = regexp.MustCompile(`^/library/sections/(\d+)/all$`)
	metadataPath = regexp.MustCompile(`^/library/metadata/([\d,]+)$`)
	childrenPath = regexp.MustCompile(`^/library/metadata/(\d+)/children$`)
	leavesPath   = regexp.MustCompile(`^/library/metadata/(\d+)/allLeaves$`) // of an artist
	refreshPath  = regexp.MustCompile(`^/library/sections/(\d+)/refresh$`)
	streamPath   = regexp.MustCompile(`^/library/streams/(\d+)$`)
	playlistPath = regexp.MustCompile(`^/playlists/(\d+)(/items)?(?:/(\d+)(/move)?)?$`)
	partPath     = regexp.MustCompile(`^/library/parts/(\d+)/1/file\.\w+$`)
)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.do(func() { s.running++; s.most = max(s.most, s.running) })
	defer s.do(func() { s.running-- })
	s.mu.Lock()
	defer s.mu.Unlock()
	path, device := r.URL.Path, r.Header.Get("X-Plex-Client-Identifier")
	s.calls = append(s.calls, r.Method+" "+r.URL.RequestURI())
	if strings.HasPrefix(path, "/api/") {
		if s.away {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		s.account(w, r, device)
		return
	}
	if s.down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if path == "/identity" {
		if r.Header.Get("X-Plex-Token") != "" {
			s.t.Error("the server was asked who it is with the access")
		}
		answer(w, 200, map[string]any{"MediaContainer": map[string]any{"size": 0, "claimed": true, "machineIdentifier": ID, "version": "1.43.6"}})
		return
	}
	token := r.Header.Get("X-Plex-Token")
	if partPath.MatchString(path) && token == "" {
		token = r.URL.Query().Get("X-Plex-Token")
	} else if r.URL.Query().Has("X-Plex-Token") {
		s.t.Errorf("the access is in the address of %s", path)
	}
	// Access to plex.tv doesn't open the music.
	if token == "" || s.access[device] != token && !(partPath.MatchString(path) && s.access[r.URL.Query().Get("X-Plex-Client-Identifier")] == token) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.busy > 0 {
		s.busy--
		w.Header().Set("Retry-After", s.wait)
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	s.music(w, r)
}

func (s *Server) account(w http.ResponseWriter, r *http.Request, device string) {
	switch path := r.URL.Path; {
	case device == "":
		w.WriteHeader(http.StatusBadRequest)
	case r.Method == "POST" && path == "/api/v2/pins":
		var q struct {
			JWK map[string]string `json:"jwk"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		pub, err := base64.RawURLEncoding.DecodeString(q.JWK["x"])
		if err != nil || len(pub) != ed25519.PublicKeySize || q.JWK["crv"] != "Ed25519" || q.JWK["kid"] == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		s.pinned[device], s.typed = pub, false
		answer(w, 201, map[string]any{"id": 77, "code": Code, "expiresIn": int(s.left.Seconds()), "authToken": nil})
	case r.Method == "GET" && pinPath.MatchString(path):
		if _, ok := s.claims(r.URL.Query().Get("deviceJWT"), device, s.pinned[device]); !ok {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		a := map[string]any{"id": 77, "code": Code, "authToken": nil}
		if s.typed {
			s.devices[device] = s.pinned[device]
			a["authToken"] = s.token()
		}
		answer(w, 200, a)
	case r.Method == "GET" && path == "/api/v2/auth/nonce":
		n := rand.Text()
		s.nonces[n] = true
		answer(w, 200, map[string]any{"nonce": n})
	case r.Method == "POST" && path == "/api/v2/auth/token":
		var q struct {
			JWT string `json:"jwt"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		c, ok := s.claims(q.JWT, device, s.devices[device])
		n, _ := c["nonce"].(string)
		if !ok || !s.nonces[n] {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		delete(s.nonces, n)
		s.renewed++
		answer(w, 200, map[string]any{"auth_token": s.token()})
	case r.Method == "GET" && path == "/api/v2/resources":
		if end, ok := s.tokens[r.Header.Get("X-Plex-Token")]; !ok || !s.now().Before(end) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if s.access[device] == "" {
			s.access[device] = rand.Text()[:20]
		}
		hs := []map[string]any{}
		for _, h := range s.hosts {
			h = maps.Clone(h)
			if h["accessToken"] = "another"; h["clientIdentifier"] == ID {
				h["accessToken"] = s.access[device]
			}
			hs = append(hs, h)
		}
		answer(w, 200, hs)
	default:
		s.t.Errorf("plex.tv doesn't have %s %s", r.Method, path)
		http.NotFound(w, r)
	}
}

func (s *Server) section(a Album) int { return 3 + max(slices.Index(s.sections, a.Folder), 0) }

func (s *Server) music(w http.ResponseWriter, r *http.Request) {
	q, path := r.URL.Query(), r.URL.Path
	list := func(ms []map[string]any, more map[string]any) {
		c := map[string]any{"size": len(ms), "identifier": "com.plexapp.plugins.library", "Metadata": ms}
		for k, v := range more {
			c[k] = v
		}
		answer(w, 200, map[string]any{"MediaContainer": c})
	}
	switch {
	case r.Method == "GET" && path == "/library/sections/all":
		ds := []map[string]any{{"key": "1", "type": "movie", "title": "Films"}}
		for i, n := range s.sections {
			ds = append(ds, map[string]any{"key": strconv.Itoa(3 + i), "type": "artist", "title": n, "scannedAt": 1 + s.scans, "refreshing": s.busyScan > 0})
		}
		if s.busyScan > 0 {
			if s.busyScan--; s.busyScan == 0 {
				s.scans++
			}
		}
		answer(w, 200, map[string]any{"MediaContainer": map[string]any{"size": len(ds), "Directory": ds}})
	case r.Method == "GET" && allPath.MatchString(path) && q.Get("type") == "9":
		key, _ := strconv.Atoi(allPath.FindStringSubmatch(path)[1])
		var ms []map[string]any
		for i, a := range s.albums {
			if s.section(a) == key {
				ms = append(ms, map[string]any{"ratingKey": Key(i), "type": "album", "guid": "plex://album/1", "title": a.Title, "parentTitle": a.Artist})
			}
		}
		s.page(r, ms, list)
	case r.Method == "GET" && allPath.MatchString(path) && (q.Get("type") == "8" || q.Get("type") == "10" && q.Get("sort") == "random"):
		key, _ := strconv.Atoi(allPath.FindStringSubmatch(path)[1])
		var ms []map[string]any
		names := map[string]map[string]any{}
		for i, a := range s.albums {
			if s.section(a) != key {
				continue
			}
			if q.Get("type") == "10" {
				for n := range a.Tracks {
					m := s.metadata(TrackKey(i, n+1))
					delete(m, "Media")
					ms = append(ms, m)
				}
			} else if m := names[a.Artist]; m != nil {
				m["childCount"] = m["childCount"].(int) + 1
			} else {
				names[a.Artist] = map[string]any{"ratingKey": ArtistKey(i), "type": "artist", "title": a.Artist, "childCount": 1}
				ms = append(ms, names[a.Artist])
			}
		}
		if q.Get("type") == "10" {
			mixed.Shuffle(len(ms), func(i, j int) { ms[i], ms[j] = ms[j], ms[i] })
		}
		s.page(r, ms, list)
	case r.Method == "POST" && refreshPath.MatchString(path):
		s.busyScan = 2
		w.WriteHeader(200)
	case r.Method == "GET" && streamPath.MatchString(path):
		n, _ := strconv.Atoi(streamPath.FindStringSubmatch(path)[1])
		if s.wordless {
			http.NotFound(w, r)
			return
		}
		a := s.albums[n-1]
		var lines []any
		timed := "1"
		for _, l := range a.Lyrics {
			x := map[string]any{"Span": []any{map[string]any{"text": l.Text}}}
			if a.Untimed {
				timed = "0"
			} else {
				x["startOffset"] = l.At.Milliseconds()
				x["Span"] = []any{map[string]any{"text": l.Text, "startOffset": l.At.Milliseconds()}}
			}
			lines = append(lines, x)
		}
		answer(w, 200, map[string]any{"MediaContainer": map[string]any{"size": 1, "Lyrics": []any{map[string]any{"timed": timed, "provider": "com.plexapp.agents.lyricfind", "Line": lines}}}})
	case r.Method == "GET" && path == "/playlists" && q.Get("playlistType") == "audio":
		var ms []map[string]any
		for _, p := range s.lists {
			ms = append(ms, s.playlist(p))
		}
		s.page(r, ms, list)
	case r.Method == "POST" && path == "/playlists":
		if !q.Has("uri") { // as the real one
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.last++
		p := &Playlist{ID: strconv.Itoa(s.last), Name: q.Get("title")}
		s.lists = append(s.lists, p)
		if !s.add(p, q.Get("uri")) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		list([]map[string]any{s.playlist(p)}, nil)
	case playlistPath.MatchString(path):
		s.change(w, r, playlistPath.FindStringSubmatch(path), list)
	case r.Method == "GET" && metadataPath.MatchString(path):
		var ms []map[string]any
		for k := range strings.SplitSeq(metadataPath.FindStringSubmatch(path)[1], ",") {
			if m := s.metadata(k); m != nil {
				ms = append(ms, m)
			}
		}
		if len(ms) == 0 {
			http.NotFound(w, r)
			return
		}
		list(ms, nil)
	case r.Method == "GET" && childrenPath.MatchString(path):
		i := s.index(childrenPath.FindStringSubmatch(path)[1])
		if i < 0 {
			http.NotFound(w, r)
			return
		}
		var ms []map[string]any
		for n := range s.albums[i].Tracks {
			m := s.metadata(TrackKey(i, n+1))
			delete(m, "Media") // it is there, but without streams
			ms = append(ms, m)
		}
		list(ms, nil)
	case r.Method == "GET" && path == "/hubs/search":
		// Tracks match by title only.
		has := func(s string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(q.Get("query"))) }
		ms, artists, names := []map[string]any{}, []map[string]any{}, map[string]bool{}
		for i, a := range s.albums {
			if name := fmt.Sprint(s.section(a), a.Artist); has(a.Artist) && !names[name] {
				names[name] = true
				artists = append(artists, map[string]any{"ratingKey": ArtistKey(i), "type": "artist", "title": a.Artist, "librarySectionID": s.section(a), "score": "0.92000"})
			}
			for n, t := range a.Tracks {
				if has(t) {
					m := s.metadata(TrackKey(i, n+1))
					delete(m, "Media")
					ms = append(ms, m)
				}
			}
		}
		if len(artists) == 0 && len(s.albums) > 0 { // Plex guesses
			artists = append(artists, map[string]any{"ratingKey": ArtistKey(0), "type": "artist", "title": s.albums[0].Artist, "librarySectionID": s.section(s.albums[0]), "score": "0.32000"})
		}
		answer(w, 200, map[string]any{"MediaContainer": map[string]any{"Hub": []any{
			map[string]any{"type": "artist", "Metadata": artists}, map[string]any{"type": "album", "Metadata": []any{}}, map[string]any{"type": "track", "Metadata": ms}}}})
	case r.Method == "GET" && leavesPath.MatchString(path):
		of := s.artist(leavesPath.FindStringSubmatch(path)[1])
		if of < 0 {
			http.NotFound(w, r)
			return
		}
		var ms []map[string]any
		for i, a := range s.albums {
			if x := s.albums[of]; a.Artist == x.Artist && a.Folder == x.Folder {
				for n := range a.Tracks {
					m := s.metadata(TrackKey(i, n+1))
					delete(m, "Media")
					ms = append(ms, m)
				}
			}
		}
		list(ms, nil)
	case r.Method == "PUT" && path == "/:/scrobble" && q.Get("identifier") == "com.plexapp.plugins.library":
		s.counts[q.Get("key")]++
		w.WriteHeader(200)
	case r.Method == "POST" && path == "/:/timeline" && q.Get("ratingKey") != "" && q.Get("state") != "":
		answer(w, 200, map[string]any{"MediaContainer": map[string]any{"size": 0}})
	case r.Method == "GET" && path == "/photo/:/transcode":
		for i, a := range s.albums {
			if q.Get("url") == "/library/metadata/"+Key(i)+"/thumb/1" && len(a.Cover) > 0 {
				_, _ = w.Write(a.Cover)
				return
			}
		}
		http.NotFound(w, r)
	case r.Method == "GET" && partPath.MatchString(path):
		if s.gone[partPath.FindStringSubmatch(path)[1]] {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "x.wav", time.Time{}, bytes.NewReader(subsonictest.Silence(s.length)))
	default:
		s.t.Errorf("Plex doesn't document %s %s", r.Method, r.URL.RequestURI())
		http.NotFound(w, r)
	}
}

// page answers with the part of a list that was asked for.
func (s *Server) page(r *http.Request, ms []map[string]any, list func([]map[string]any, map[string]any)) {
	total := len(ms)
	from, _ := strconv.Atoi(r.Header.Get("X-Plex-Container-Start"))
	size, err := strconv.Atoi(r.Header.Get("X-Plex-Container-Size"))
	if err != nil {
		s.t.Error("a long list was asked for as a whole")
	}
	from = min(from, total)
	list(ms[from:min(from+size, total)], map[string]any{"totalSize": total, "offset": from})
}

func (s *Server) playlist(p *Playlist) map[string]any {
	return map[string]any{"ratingKey": p.ID, "key": "/playlists/" + p.ID + "/items", "type": "playlist", "playlistType": "audio", "title": p.Name, "smart": p.Smart,
		"leafCount": len(p.Tracks), "duration": int64(len(p.Tracks)) * s.length.Milliseconds(), "updatedAt": s.now().Unix()}
}

// add puts tracks at the end of a playlist.
func (s *Server) add(p *Playlist, uri string) bool {
	ids, ok := strings.CutPrefix(uri, "server://"+ID+"/com.plexapp.plugins.library/library/metadata/")
	for id := range strings.SplitSeq(ids, ",") {
		if ok = ok && s.metadata(id) != nil; !ok {
			return false
		}
		if slices.Contains(p.Tracks, id) {
			continue // as the real one
		}
		s.last++
		p.Tracks, p.items = append(p.Tracks, id), append(p.items, s.last)
	}
	return ok
}

// change answers a call about a playlist: m has its ID, "/items", the number
// of an item and "/move", as far as the path has them.
func (s *Server) change(w http.ResponseWriter, r *http.Request, m []string, list func([]map[string]any, map[string]any)) {
	at := slices.IndexFunc(s.lists, func(p *Playlist) bool { return p.ID == m[1] })
	if at < 0 {
		http.NotFound(w, r)
		return
	}
	p, q := s.lists[at], r.URL.Query()
	n, _ := strconv.Atoi(m[3])
	item := slices.Index(p.items, n)
	if m[3] != "" && item < 0 {
		http.NotFound(w, r)
		return
	}
	if m[2] != "" && r.Method != "GET" && p.Smart {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch what := r.Method + m[2]; {
	case what == "GET":
	case what == "PUT" && q.Get("title") != "":
		p.Name = q.Get("title")
	case what == "DELETE":
		s.lists = slices.Delete(s.lists, at, at+1)
		w.WriteHeader(http.StatusNoContent)
		return
	case what == "GET/items" && m[3] == "":
		var ms []map[string]any
		for i, k := range p.Tracks {
			if x := s.metadata(k); x != nil { // what is gone is only counted
				delete(x, "Media")
				x["playlistItemID"] = p.items[i]
				ms = append(ms, x)
			}
		}
		s.page(r, ms, list)
		return
	case what == "PUT/items" && m[3] == "":
		if !s.add(p, q.Get("uri")) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	case what == "DELETE/items" && m[3] == "":
		p.Tracks, p.items = nil, nil
	case what == "DELETE/items" && m[4] == "":
		p.Tracks, p.items = slices.Delete(p.Tracks, item, item+1), slices.Delete(p.items, item, item+1)
	case what == "PUT/items" && m[4] != "":
		track, to := p.Tracks[item], 0
		p.Tracks, p.items = slices.Delete(p.Tracks, item, item+1), slices.Delete(p.items, item, item+1)
		if after := q.Get("after"); after != "" {
			x, _ := strconv.Atoi(after)
			if to = slices.Index(p.items, x) + 1; to == 0 {
				s.t.Errorf("moved after %s, which isn't there", after)
			}
		}
		p.Tracks, p.items = slices.Insert(p.Tracks, to, track), slices.Insert(p.items, to, n)
	default:
		s.t.Errorf("Plex doesn't document %s %s", r.Method, r.URL.RequestURI())
	}
	list([]map[string]any{s.playlist(p)}, nil)
}

// artist returns the first album of an artist, or -1.
func (s *Server) artist(key string) int {
	if n, _ := strconv.Atoi(key); n >= artists && n-artists < len(s.albums) {
		return n - artists
	}
	return -1
}

func (s *Server) index(key string) int {
	n, _ := strconv.Atoi(key)
	if i := n/1000 - 1; n%1000 == 0 && i >= 0 && i < len(s.albums) {
		return i
	}
	return -1
}

// metadata returns an album or a track with all that the server knows.
func (s *Server) metadata(key string) map[string]any {
	if i := s.artist(key); i >= 0 {
		name := s.albums[i].Artist
		similar := []map[string]string{}
		for _, x := range s.similar[name] {
			similar = append(similar, map[string]string{"tag": x})
		}
		return map[string]any{"ratingKey": key, "type": "artist", "guid": "plex://artist/1", "title": name, "Similar": similar, "Guid": []any{map[string]string{"id": "mbid://mb-" + name}}}
	}
	n, _ := strconv.Atoi(key)
	i, track := n/1000-1, n%1000
	if i < 0 || i >= len(s.albums) || track > len(s.albums[i].Tracks) {
		return nil
	}
	a := s.albums[i]
	thumb := "/library/metadata/" + Key(i) + "/thumb/1"
	if track == 0 {
		gs := []map[string]string{}
		for _, g := range a.Genres {
			gs = append(gs, map[string]string{"tag": g})
		}
		m := map[string]any{"ratingKey": key, "type": "album", "guid": "plex://album/1", "title": a.Title, "parentTitle": a.Artist, "parentRatingKey": ArtistKey(i), "leafCount": len(a.Tracks),
			"addedAt": max(a.Created.Unix(), 0), "updatedAt": s.now().Unix(), "Genre": gs, "thumb": thumb, "librarySectionID": s.section(a)}
		if a.Year > 0 {
			m["year"] = a.Year
		}
		if a.Plays > 0 {
			m["viewCount"], m["lastViewedAt"] = a.Plays, a.Played.Unix()
		}
		return m
	}
	suffix := a.Suffix
	if suffix == "" {
		suffix = "mp3"
	}
	audio := map[string]any{"id": n, "streamType": 2, "codec": suffix}
	loudest := -100.
	for _, l := range a.Loud {
		loudest = max(loudest, l)
	}
	if track <= len(a.Loud) {
		gain := fmt.Sprintf("%.2f", -18-loudest)
		audio["gain"], audio["albumGain"], audio["albumPeak"], audio["peak"], audio["loudness"] = gain, gain, "1.000000", "0.500000", fmt.Sprintf("%.2f", a.Loud[track-1])
	}
	streams := []any{audio}
	if track == 1 && len(a.Lyrics) > 0 {
		streams = append(streams, map[string]any{"id": i + 1, "key": fmt.Sprint("/library/streams/", i+1), "streamType": 4, "codec": "lrc", "format": "lrc"})
	}
	m := map[string]any{"ratingKey": key, "type": "track", "guid": "plex://track/1", "title": a.Tracks[track-1], "parentTitle": a.Title, "parentRatingKey": Key(i), "grandparentRatingKey": ArtistKey(i), "grandparentTitle": a.Artist,
		"parentThumb": thumb, "index": track, "parentIndex": 1, "duration": s.length.Milliseconds(), "librarySectionID": s.section(a),
		"Media": []any{map[string]any{"id": n, "audioCodec": suffix, "container": suffix, "Part": []any{
			map[string]any{"id": n, "key": "/library/parts/" + key + "/1/file." + suffix, "Stream": streams}}}}}
	if a.By != "" {
		m["originalTitle"] = a.By
	}
	if s.counts[key] > 0 {
		m["viewCount"], m["lastViewedAt"] = s.counts[key], s.now().Unix()
	}
	return m
}
