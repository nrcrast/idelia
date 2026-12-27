// Package subsonictest is a fake Subsonic server for tests. Its music is
// silence.
package subsonictest

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// User and Password are the account the server accepts.
const User, Password = "listener", "correct horse"

// Album is an album on the server. Track i has the ID "<album ID>-<i>",
// counted from 1.
type Album struct {
	ID, Title, Artist string
	Year              int
	Tracks            []string // titles
	Suffix            string   // of its files; default "mp3"
	Empty             bool     // listed, but its tracks are gone
}

// Server is a fake server.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	albums   []Album
	length   time.Duration
	missing  map[string]bool
	down     bool
	similar  map[string][]string
	requests []*http.Request
}

// New starts a server with albums whose tracks last length each.
func New(t testing.TB, length time.Duration, albums ...Album) *Server {
	s := &Server{albums: albums, length: length, missing: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Lose makes the server unable to send a track's file.
func (s *Server) Lose(trackID string) { s.mu.Lock(); s.missing[trackID] = true; s.mu.Unlock() }

// SetSimilar sets the artists similar to one. An artist's ID is "ar-" and the
// name.
func (s *Server) SetSimilar(artist string, similar ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.similar == nil {
		s.similar = map[string][]string{}
	}
	s.similar[artist] = similar
}

// SetDown makes every request fail, or work again.
func (s *Server) SetDown(v bool) { s.mu.Lock(); s.down = v; s.mu.Unlock() }

// Requests returns the requests for a method such as "stream".
func (s *Server) Requests(method string) []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*http.Request
	for _, r := range s.requests {
		if r.URL.Path == "/rest/"+method+".view" {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	if s.down {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	q := r.URL.Query()
	sum := md5.Sum([]byte(Password + q.Get("s")))
	if q.Get("u") != User || q.Get("t") != hex.EncodeToString(sum[:]) {
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 40, "message": "Wrong username or password"}})
		return
	}
	switch r.URL.Path {
	case "/rest/ping.view", "/rest/scrobble.view":
		answer(w, "ok", nil)
	case "/rest/getAlbumList2.view":
		size, _ := strconv.Atoi(q.Get("size"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		from := min(offset, len(s.albums))
		answer(w, "ok", map[string]any{"albumList2": map[string]any{"album": s.albumsJSON(s.albums[from:min(from+size, len(s.albums))])}})
	case "/rest/getAlbum.view":
		for _, a := range s.albums {
			if a.ID == q.Get("id") {
				answer(w, "ok", map[string]any{"album": map[string]any{"song": s.songs(a)}})
				return
			}
		}
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 70, "message": "Album not found"}})
	case "/rest/getArtists.view":
		as := []map[string]any{}
		for _, a := range s.albums {
			as = append(as, map[string]any{"id": "ar-" + a.Artist, "name": a.Artist})
		}
		answer(w, "ok", map[string]any{"artists": map[string]any{"index": []any{map[string]any{"name": "#", "artist": as}}}})
	case "/rest/getArtistInfo2.view":
		as := []map[string]any{}
		for _, n := range s.similar[strings.TrimPrefix(q.Get("id"), "ar-")] {
			as = append(as, map[string]any{"name": n})
		}
		answer(w, "ok", map[string]any{"artistInfo2": map[string]any{"similarArtist": as}})
	case "/rest/search3.view":
		songs := []map[string]any{}
		for _, a := range s.albums {
			for _, x := range s.songs(a) {
				// Like Navidrome: every word is somewhere in the names.
				text, found := strings.ToLower(fmt.Sprint(x["title"], " ", x["artist"], " ", x["album"])), true
				for _, w := range strings.Fields(strings.ToLower(q.Get("query"))) {
					found = found && (w == "&" || strings.Contains(text, w))
				}
				if found {
					songs = append(songs, x)
				}
			}
		}
		answer(w, "ok", map[string]any{"searchResult3": map[string]any{
			"song": songs}})
	case "/rest/stream.view":
		if s.missing[q.Get("id")] {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "x.wav", time.Time{}, bytes.NewReader(Silence(s.length)))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) albumsJSON(as []Album) []map[string]any {
	out := []map[string]any{}
	for _, a := range as {
		out = append(out, map[string]any{"id": a.ID, "name": a.Title, "artist": a.Artist, "year": a.Year,
			"songCount": len(a.Tracks), "duration": len(a.Tracks) * int(s.length.Seconds())})
	}
	return out
}

func (s *Server) songs(a Album) []map[string]any {
	var out []map[string]any
	if a.Empty {
		return nil
	}
	suffix := a.Suffix
	if suffix == "" {
		suffix = "mp3"
	}
	for i, t := range a.Tracks {
		out = append(out, map[string]any{"id": fmt.Sprintf("%s-%d", a.ID, i+1), "title": t, "artist": a.Artist, "album": a.Title, "albumId": a.ID,
			"track": i + 1, "discNumber": 1, "suffix": suffix, "bitRate": 256, "duration": int(s.length.Seconds())})
	}
	return out
}

func answer(w http.ResponseWriter, status string, more map[string]any) {
	r := map[string]any{"status": status, "version": "1.16.1", "type": "navidrome"}
	for k, v := range more {
		r[k] = v
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": r})
}

// Silence returns a WAV file of the given length.
func Silence(d time.Duration) []byte {
	const rate = 8000
	n := int(d.Seconds()*rate) * 2
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+n))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(n))
	b.Write(make([]byte, n))
	return b.Bytes()
}
