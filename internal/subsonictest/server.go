// Package subsonictest is a fake Subsonic server for tests and for the demo.
// Its music is silence.
package subsonictest

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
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
	Genres            []string
	Tracks            []string // titles
	Suffix            string   // of its files; default "mp3"
	Empty             bool     // listed, but its tracks are gone
	Created           time.Time
	Changed           time.Time // default: Created
	Plays             int
	Played            time.Time
	Folder            string          // the library it is in; default "Main"
	PerDisc           int             // tracks on each disc; default all
	DiscTitles        []string        // may be shorter than there are discs
	By                string          // its tracks' artist; default Artist
	Cover             []byte          // a picture; none if empty
	Lyrics            []Line          // of its first track
	Untimed           bool            // the lyrics have no times
	Lengths           []time.Duration // of its tracks; default the server's
}

// long returns how long track i lasts, counted from 0.
func (a Album) long(i int, otherwise time.Duration) time.Duration {
	if i < len(a.Lengths) {
		return a.Lengths[i]
	}
	return otherwise
}

func (a Album) seconds(otherwise time.Duration) int {
	n := 0
	for i := range a.Tracks {
		n += int(a.long(i, otherwise).Seconds())
	}
	return n
}

// Line is a line of lyrics.
type Line struct {
	At   time.Duration
	Text string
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
	played   map[string]time.Time
	counts   map[string]int
	lists    []*Playlist
	found    []Album // by the next scan
	scan     int     // answers until it is done
	scans    int
	noScan   bool
	held     map[string]chan struct{}
	mute     bool
	cut      bool
	requests []*http.Request
}

// New starts a server with albums whose tracks last length each.
func New(t testing.TB, length time.Duration, albums ...Album) *Server {
	s := Start(length, albums...)
	t.Cleanup(s.Close)
	return s
}

// Start is New without a test. The caller closes the server.
func Start(length time.Duration, albums ...Album) *Server {
	s := &Server{albums: albums, length: length, missing: map[string]bool{}, played: map[string]time.Time{}, counts: map[string]int{}, held: map[string]chan struct{}{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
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
func (s *Server) SetDown(v bool) { s.mu.Lock(); s.down, s.cut = v, false; s.mu.Unlock() }

// Drop puts albums where the server only finds them with its next scan.
func (s *Server) Drop(as ...Album) { s.mu.Lock(); s.found = append(s.found, as...); s.mu.Unlock() }

// Scan lets the server scan by itself: it finds what was dropped, and albums
// with an ID it knows are replaced.
func (s *Server) Scan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.found {
		if i := slices.IndexFunc(s.albums, func(b Album) bool { return b.ID == a.ID }); i >= 0 {
			s.albums[i] = a
		} else {
			s.albums = append(s.albums, a)
		}
	}
	s.found, s.scans = nil, s.scans+1
}

// ForbidScan lets the user start no scan.
func (s *Server) ForbidScan() { s.mu.Lock(); s.noScan = true; s.mu.Unlock() }

// SetMute makes the server count plays but fail to answer, or work again.
func (s *Server) SetMute(v bool) { s.mu.Lock(); s.mute = v; s.mu.Unlock() }

// Cut makes the server go away while it sends files: only the first twentieth
// of each arrives. SetDown(false) ends that.
func (s *Server) Cut() { s.mu.Lock(); s.cut = true; s.mu.Unlock() }

// Count returns how often a track was counted as played.
func (s *Server) Count(trackID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[trackID]
}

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

// Hold makes the tracks of an album arrive only once release is called.
func (s *Server) Hold(albumID string) (release func()) {
	ch := make(chan struct{})
	s.mu.Lock()
	s.held[albumID] = ch
	s.mu.Unlock()
	return sync.OnceFunc(func() { close(ch) })
}

// HoldLists makes lists of albums arrive only once release is called.
func (s *Server) HoldLists() (release func()) { return s.Hold("") }

// folders returns the names of the server's libraries; their IDs count from 1.
func (s *Server) folders() []string {
	out := []string{"Main"}
	for _, a := range s.albums {
		if a.Folder != "" && !slices.Contains(out, a.Folder) {
			out = append(out, a.Folder)
		}
	}
	return out
}

// in returns the albums in the library that a request asks for. Like
// Navidrome, it ignores one that doesn't exist.
func (s *Server) in(id string) []Album {
	names := s.folders()
	n, err := strconv.Atoi(id)
	if err != nil || n < 1 || n > len(names) {
		return slices.Clone(s.albums)
	}
	return slices.DeleteFunc(slices.Clone(s.albums), func(a Album) bool { return a.Folder != names[n-1] && (a.Folder != "" || n > 1) })
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	hold := s.held[r.URL.Query().Get("id")] // requests for lists have none
	s.mu.Unlock()
	if hold != nil {
		<-hold
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	if s.down || s.cut && r.URL.Path == "/rest/ping.view" {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_ = r.ParseForm()
	q := r.Form
	sum := md5.Sum([]byte(Password + q.Get("s")))
	if q.Get("u") != User || q.Get("t") != hex.EncodeToString(sum[:]) {
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 40, "message": "Wrong username or password"}})
		return
	}
	switch r.URL.Path {
	case "/rest/ping.view":
		answer(w, "ok", nil)
	case "/rest/scrobble.view":
		if ms, err := strconv.ParseInt(q.Get("time"), 10, 64); err == nil && q.Get("submission") == "true" {
			s.played[q.Get("id")] = time.UnixMilli(ms)
			s.counts[q.Get("id")]++
		}
		if s.mute {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		answer(w, "ok", nil)
	case "/rest/getSong.view":
		x := map[string]any{"id": q.Get("id")}
		if at, ok := s.played[q.Get("id")]; ok {
			x["played"] = at.UTC().Format(time.RFC3339Nano)
		}
		answer(w, "ok", map[string]any{"song": x})
	case "/rest/getAlbumList2.view":
		size, _ := strconv.Atoi(q.Get("size"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		as := s.in(q.Get("musicFolderId"))
		if q.Get("type") == "newest" { // like Navidrome with RecentlyAddedByModTime
			when := func(a Album) time.Time {
				if a.Changed.IsZero() {
					return a.Created
				}
				return a.Changed
			}
			slices.SortStableFunc(as, func(a, b Album) int { return when(b).Compare(when(a)) })
		}
		from := min(offset, len(as))
		answer(w, "ok", map[string]any{"albumList2": map[string]any{"album": s.albumsJSON(as[from:min(from+size, len(as))])}})
	case "/rest/getAlbum.view":
		for _, a := range s.albums {
			if a.ID == q.Get("id") {
				discs := []map[string]any{}
				for i, t := range a.DiscTitles {
					discs = append(discs, map[string]any{"disc": i + 1, "title": t})
				}
				answer(w, "ok", map[string]any{"album": map[string]any{"song": s.songs(a), "discTitles": discs}})
				return
			}
		}
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 70, "message": "Album not found"}})
	case "/rest/getMusicFolders.view":
		var fs []any
		for i, n := range s.folders() {
			fs = append(fs, map[string]any{"id": i + 1, "name": n})
		}
		answer(w, "ok", map[string]any{"musicFolders": map[string]any{"musicFolder": fs}})
	case "/rest/getArtists.view":
		n := map[string]int{}
		var names []string
		for _, a := range s.in(q.Get("musicFolderId")) {
			if n[a.Artist]++; n[a.Artist] == 1 {
				names = append(names, a.Artist)
			}
		}
		as := []map[string]any{}
		for _, a := range names {
			as = append(as, map[string]any{"id": "ar-" + a, "name": a, "albumCount": n[a]})
		}
		answer(w, "ok", map[string]any{"artists": map[string]any{"index": []any{map[string]any{"name": "#", "artist": as}}}})
	case "/rest/getArtistInfo2.view":
		as := []map[string]any{}
		for _, n := range s.similar[strings.TrimPrefix(q.Get("id"), "ar-")] {
			as = append(as, map[string]any{"name": n})
		}
		answer(w, "ok", map[string]any{"artistInfo2": map[string]any{"similarArtist": as, "musicBrainzId": "mb-" + strings.TrimPrefix(q.Get("id"), "ar-")}})
	case "/rest/getRandomSongs.view":
		songs := []map[string]any{}
		for _, a := range s.in(q.Get("musicFolderId")) {
			songs = append(songs, s.songs(a)...)
		}
		rand.Shuffle(len(songs), func(i, j int) { songs[i], songs[j] = songs[j], songs[i] })
		size, _ := strconv.Atoi(q.Get("size"))
		answer(w, "ok", map[string]any{"randomSongs": map[string]any{"song": songs[:min(size, len(songs))]}})
	case "/rest/getPlaylists.view", "/rest/getPlaylist.view", "/rest/createPlaylist.view", "/rest/updatePlaylist.view", "/rest/deletePlaylist.view":
		s.playlist(w, strings.TrimSuffix(path.Base(r.URL.Path), ".view"), q)
	case "/rest/startScan.view", "/rest/getScanStatus.view":
		if strings.Contains(r.URL.Path, "start") {
			if s.noScan {
				answer(w, "failed", map[string]any{"error": map[string]any{"code": 50, "message": "User is not authorized for the given operation"}})
				return
			}
			s.scan = 3
		} else if s.scan > 0 {
			if s.scan--; s.scan == 0 {
				s.albums, s.found, s.scans = append(s.albums, s.found...), nil, s.scans+1
			}
		}
		// Like Navidrome, it doesn't say at once that it has started.
		answer(w, "ok", map[string]any{"scanStatus": map[string]any{"scanning": s.scan == 1 || s.scan == 2, "lastScan": fmt.Sprint("scan ", s.scans)}})
	case "/rest/search3.view":
		songs := []map[string]any{}
		for _, a := range s.in(q.Get("musicFolderId")) {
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
	case "/rest/getLyricsBySongId.view":
		all := []map[string]any{}
		for _, a := range s.albums {
			if a.ID+"-1" != q.Get("id") || len(a.Lyrics) == 0 {
				continue
			}
			var ls []map[string]any
			for _, l := range a.Lyrics {
				x := map[string]any{"value": l.Text}
				if !a.Untimed {
					x["start"] = l.At.Milliseconds()
				}
				ls = append(ls, x)
			}
			all = append(all, map[string]any{"lang": "xxx", "synced": !a.Untimed, "line": ls})
		}
		answer(w, "ok", map[string]any{"lyricsList": map[string]any{"structuredLyrics": all}})
	case "/rest/getCoverArt.view":
		for _, a := range s.albums {
			if "al-"+a.ID == q.Get("id") && len(a.Cover) > 0 {
				w.Header().Set("Content-Type", http.DetectContentType(a.Cover))
				_, _ = w.Write(a.Cover)
				return
			}
		}
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 70, "message": "Artwork not found"}})
	case "/rest/stream.view":
		if s.missing[q.Get("id")] {
			http.NotFound(w, r)
			return
		}
		length := s.length
		for _, a := range s.albums {
			for i := range a.Lengths {
				if fmt.Sprintf("%s-%d", a.ID, i+1) == q.Get("id") {
					length = a.Lengths[i]
				}
			}
		}
		music := Silence(length)
		if s.cut {
			broken(w, r, music)
			return
		}
		http.ServeContent(w, r, "x.wav", time.Time{}, bytes.NewReader(music))
	default:
		http.NotFound(w, r)
	}
}

// broken sends the part of a file that is before the break.
func broken(w http.ResponseWriter, r *http.Request, file []byte) {
	from, end := 0, len(file)/20
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from); err == nil {
		if from >= end {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(file)-1, len(file)))
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(file)-from))
	if r.Header.Get("Range") != "" {
		w.WriteHeader(http.StatusPartialContent)
	}
	_, _ = w.Write(file[from:end])
}

func (s *Server) albumsJSON(as []Album) []map[string]any {
	out := []map[string]any{}
	for _, a := range as {
		x := map[string]any{"id": a.ID, "name": a.Title, "artist": a.Artist, "year": a.Year,
			"songCount": len(a.Tracks), "duration": a.seconds(s.length)}
		if len(a.Genres) > 0 {
			gs := []map[string]string{}
			for _, g := range a.Genres {
				gs = append(gs, map[string]string{"name": g})
			}
			x["genre"], x["genres"] = a.Genres[0], gs
		}
		if !a.Created.IsZero() {
			x["created"] = a.Created.Format(time.RFC3339Nano)
		}
		if a.Plays > 0 {
			x["playCount"], x["played"] = a.Plays, a.Played.Format(time.RFC3339Nano)
		}
		out = append(out, x)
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
	by := a.By
	if by == "" {
		by = a.Artist
	}
	per := a.PerDisc
	if per == 0 {
		per = max(len(a.Tracks), 1)
	}
	for i, t := range a.Tracks {
		out = append(out, map[string]any{"id": fmt.Sprintf("%s-%d", a.ID, i+1), "title": t, "artist": by, "album": a.Title, "albumId": a.ID, "coverArt": "al-" + a.ID,
			"track": i%per + 1, "discNumber": i/per + 1, "suffix": suffix, "bitRate": 256, "duration": int(a.long(i, s.length).Seconds())})
	}
	return out
}

func answer(w http.ResponseWriter, status string, more map[string]any) {
	r := map[string]any{"status": status, "version": "1.16.1", "type": "navidrome"}
	for k, v := range more {
		r[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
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
