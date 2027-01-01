package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
)

// Whole is a library with everything that pages can ask for.
type Whole interface {
	music.Playlists
	Random(ctx context.Context, n int) ([]music.Track, error)
	ArtistIDs(ctx context.Context) (map[string]string, error)
	ArtistInfo(ctx context.Context, id string) (mbid string, similar []string, err error)
	Playing(ctx context.Context, trackID string) error
	Played(ctx context.Context, trackID string, at time.Time) error
	LastPlayed(ctx context.Context, trackID string) (time.Time, error)
	Lyrics(ctx context.Context, t music.Track) (*lyrics.Lyrics, error)
	Cover(ctx context.Context, t music.Track) ([]byte, error)
	LastScan(ctx context.Context) (string, error)
	Scan(ctx context.Context) error
}

const (
	listFresh = 5 * time.Second // pages of one list come quickly after another
	scanLimit = time.Hour
	scanStart = 2 * time.Second // after this, it runs
	mostPage  = 500             // albums or tracks in an answer
)

// owned is a library that the server answers for, with what it has to remember
// between calls.
type owned struct {
	Whole
	folder string

	mu     sync.Mutex // while the albums are read
	albums []music.Album
	at     time.Time

	scan     sync.Mutex
	scanning bool
}

// owned returns a library, which stays the same as long as its config does.
func (s *Server) owned(l config.Library) (*owned, error) {
	key := strings.Join([]string{l.Name, l.Type, l.URL, l.Folder, l.Host, l.Device}, "\x00")
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.own[key]; o != nil {
		return o, nil
	}
	x, err := s.o.Keeper.Open(l)
	if err != nil {
		return nil, err
	}
	if s.own == nil {
		s.own = map[string]*owned{}
	}
	for k := range s.own { // what it was before
		if strings.HasPrefix(k, l.Name+"\x00") {
			delete(s.own, k)
		}
	}
	s.own[key] = &owned{Whole: x, folder: l.Folder}
	return s.own[key], nil
}

// list returns all albums. The first page of a list reads them again.
func (o *owned) list(ctx context.Context, first bool) ([]music.Album, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.at.IsZero() || first && time.Since(o.at) > listFresh {
		var all []music.Album
		if err := o.Albums(ctx, func(as []music.Album) { all = as }); err != nil {
			return nil, err
		}
		o.albums, o.at = slices.Clone(all), time.Now()
	}
	return o.albums, nil
}

// look has the library look for new files. It returns once that runs, or with
// why it can't.
func (o *owned) look(ctx context.Context) error {
	o.scan.Lock()
	if o.scanning {
		o.scan.Unlock()
		return nil
	}
	o.scanning = true
	o.scan.Unlock()
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scanLimit)
		defer cancel()
		err := o.Scan(ctx)
		o.scan.Lock()
		o.scanning = false
		o.scan.Unlock()
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(scanStart):
	case <-ctx.Done():
	}
	return nil
}

type object = map[string]any

// library answers a call of the Subsonic API from a library whose server speaks
// something else.
func (s *Server) library(w http.ResponseWriter, r *http.Request, call string, q url.Values, l config.Library) {
	o, err := s.owned(l)
	if err != nil {
		fail(w, http.StatusBadGateway, errors.New("the server's library can't be used"))
		return
	}
	ctx := r.Context()
	id := q.Get("id")
	switch call {
	case "stream":
		src, err := o.Source(music.Track{ID: id, Library: l.Name})
		var ask *http.Request
		if err == nil {
			if ask, err = http.NewRequestWithContext(ctx, http.MethodGet, src, nil); err != nil {
				err = errors.New("the server's address can't be used") // it has the access in it
			}
		}
		if err != nil {
			fileFailed(w, err)
			return
		}
		s.pass(w, r, ask, l.Name, true)
		return
	case "getCoverArt":
		b, err := o.Cover(ctx, music.Track{ID: id, Cover: id})
		kind := http.DetectContentType(b)
		if err == nil && !strings.HasPrefix(kind, "image/") {
			err = errors.New("the server has no cover")
		}
		if err != nil {
			fileFailed(w, err)
			return
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(b)
		return
	}
	x, err := o.answer(ctx, call, q)
	switch {
	case ctx.Err() != nil:
	case errors.Is(err, music.ErrUnreachable):
		fail(w, http.StatusBadGateway, err)
	case err != nil:
		said(w, "failed", object{"error": object{"code": 0, "message": err.Error()}})
	default:
		said(w, "ok", x)
	}
}

func fileFailed(w http.ResponseWriter, err error) {
	code := http.StatusNotFound
	if errors.Is(err, music.ErrUnreachable) || errors.Is(err, music.ErrRefused) {
		code = http.StatusBadGateway
	}
	fail(w, code, err)
}

func said(w http.ResponseWriter, status string, x object) {
	all := object{"status": status, "version": "1.16.1", "type": "plex", "openSubsonic": true}
	for k, v := range x {
		all[k] = v
	}
	answer(w, object{"subsonic-response": all}, nil)
}

// answer returns what belongs into the answer to a call.
func (o *owned) answer(ctx context.Context, call string, q url.Values) (object, error) {
	id := q.Get("id")
	number := func(name string, most int) int {
		n, _ := strconv.Atoi(q.Get(name))
		return max(0, min(n, most))
	}
	switch call {
	case "ping":
		return nil, o.Check(ctx)
	case "getMusicFolders":
		fs := []object{}
		if o.folder != "" {
			fs = append(fs, object{"id": 1, "name": o.folder}) // the only one that o has
		}
		return object{"musicFolders": object{"musicFolder": fs}}, nil
	case "getAlbumList2":
		from := number("offset", 1<<30)
		newest := q.Get("type") == "newest"
		as, err := o.list(ctx, from == 0 && !newest)
		if newest {
			as = slices.Clone(as)
			slices.SortStableFunc(as, func(a, b music.Album) int { return b.Added.Compare(a.Added) })
		}
		from = min(from, len(as))
		return object{"albumList2": object{"album": albumsJSON(as[from:min(from+number("size", mostPage), len(as))])}}, err
	case "getAlbum":
		ts, err := o.Tracks(ctx, id)
		return object{"album": object{"id": id, "song": songs(ts)}}, err
	case "search3":
		ts, err := o.Search(ctx, q.Get("query"))
		return object{"searchResult3": object{"song": songs(ts[:min(len(ts), number("songCount", mostPage))])}}, err
	case "getRandomSongs":
		ts, err := o.Random(ctx, number("size", mostPage))
		return object{"randomSongs": object{"song": songs(ts)}}, err
	case "getArtists":
		ids, err := o.ArtistIDs(ctx)
		as := []object{}
		for name, id := range ids {
			as = append(as, object{"id": id, "name": name, "albumCount": 1})
		}
		return object{"artists": object{"index": []object{{"name": "#", "artist": as}}}}, err
	case "getArtistInfo2":
		mbid, names, err := o.ArtistInfo(ctx, id)
		as := []object{}
		for _, n := range names {
			as = append(as, object{"name": n})
		}
		return object{"artistInfo2": object{"musicBrainzId": mbid, "similarArtist": as}}, err
	case "getSong":
		at, err := o.LastPlayed(ctx, id)
		x := object{"id": id}
		if !at.IsZero() {
			x["played"] = at.UTC().Format(time.RFC3339)
		}
		return object{"song": x}, err
	case "scrobble":
		if q.Get("submission") == "false" {
			return nil, o.Playing(ctx, id)
		}
		at := time.Now()
		if ms, err := strconv.ParseInt(q.Get("time"), 10, 64); err == nil {
			at = time.UnixMilli(ms)
		}
		return nil, o.Played(ctx, id, at)
	case "getLyricsBySongId":
		l, err := o.Lyrics(ctx, music.Track{ID: id})
		all := []object{}
		if l != nil {
			lines := []object{}
			for _, x := range l.Lines {
				lines = append(lines, object{"start": x.At.Milliseconds(), "value": x.Text})
			}
			all = append(all, object{"lang": "xxx", "synced": l.Timed, "line": lines})
		}
		return object{"lyricsList": object{"structuredLyrics": all}}, err
	case "getScanStatus", "startScan":
		if call == "startScan" {
			if err := o.look(ctx); err != nil {
				return nil, err
			}
		}
		o.scan.Lock()
		running := o.scanning
		o.scan.Unlock()
		if running {
			return object{"scanStatus": object{"scanning": true}}, nil
		}
		last, err := o.LastScan(ctx)
		return object{"scanStatus": object{"scanning": last == "", "lastScan": last}}, err
	}
	return o.playlist(ctx, call, q)
}

func (o *owned) playlist(ctx context.Context, call string, q url.Values) (object, error) {
	id := q.Get("playlistId")
	switch call {
	case "getPlaylists":
		ps, err := o.Playlists(ctx)
		out := []object{}
		for _, p := range ps {
			out = append(out, object{"id": p.ID, "name": p.Name, "songCount": p.Tracks, "duration": int(p.Length.Seconds()),
				"changed": p.Changed.UTC().Format(time.RFC3339), "readonly": p.ReadOnly})
		}
		return object{"playlists": object{"playlist": out}}, err
	case "getPlaylist":
		ts, err := o.PlaylistTracks(ctx, q.Get("id"))
		return object{"playlist": object{"id": q.Get("id"), "entry": songs(ts)}}, err
	case "deletePlaylist":
		return nil, o.DeletePlaylist(ctx, q.Get("id"))
	case "createPlaylist":
		if id == "" {
			return nil, o.CreatePlaylist(ctx, q.Get("name"), q["songId"])
		}
		// The page has looked whether it is as it was.
		return nil, o.replace(ctx, id, func([]string) []string { return q["songId"] })
	case "updatePlaylist":
		if name := q.Get("name"); name != "" {
			if err := o.RenamePlaylist(ctx, id, name); err != nil {
				return nil, err
			}
		}
		if out := q["songIndexToRemove"]; len(out) > 0 {
			if err := o.replace(ctx, id, func(was []string) (now []string) {
				for i, x := range was {
					if !slices.Contains(out, strconv.Itoa(i)) {
						now = append(now, x)
					}
				}
				return now
			}); err != nil {
				return nil, err
			}
		}
		if more := q["songIdToAdd"]; len(more) > 0 {
			return nil, o.AddToPlaylist(ctx, id, more)
		}
		return nil, nil
	}
	return nil, errors.New("the server doesn't pass this on")
}

// replace changes the tracks of a playlist, whatever they are now.
func (o *owned) replace(ctx context.Context, id string, change func([]string) []string) error {
	ts, err := o.PlaylistTracks(ctx, id)
	if err != nil {
		return err
	}
	was := make([]string, len(ts))
	for i, t := range ts {
		was[i] = t.ID
	}
	const gone = 1 << 30 // the page has asked the user about those without a file
	return o.ReplacePlaylist(ctx, id, was, change(was), gone)
}

func albumsJSON(as []music.Album) []object {
	out := []object{}
	for _, a := range as {
		gs := []object{}
		for _, g := range a.Genres {
			gs = append(gs, object{"name": g})
		}
		x := object{"id": a.ID, "name": a.Title, "artist": a.Artist, "year": a.Year, "genres": gs, "songCount": a.Tracks,
			"duration": int(a.Length.Seconds()), "playCount": a.Plays}
		if !a.Added.IsZero() {
			x["created"] = a.Added.UTC().Format(time.RFC3339)
		}
		if !a.Played.IsZero() {
			x["played"] = a.Played.UTC().Format(time.RFC3339)
		}
		out = append(out, x)
	}
	return out
}

func songs(ts []music.Track) []object {
	out := []object{}
	for _, t := range ts {
		x := object{"id": t.ID, "title": t.Title, "artist": t.Artist, "album": t.Album, "albumId": t.AlbumID, "track": t.Number, "discNumber": t.Disc,
			"duration": int(t.Length.Seconds()), "suffix": strings.ToLower(t.Format), "coverArt": t.Cover}
		gain := object{}
		if g := t.TrackGain; g != nil {
			gain["trackGain"], gain["trackPeak"] = g.DB, g.Peak
		}
		if g := t.AlbumGain; g != nil {
			gain["albumGain"], gain["albumPeak"] = g.DB, g.Peak
		}
		if len(gain) > 0 {
			x["replayGain"] = gain
		}
		out = append(out, x)
	}
	return out
}
