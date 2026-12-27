package subsonictest

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
)

// Playlist is a playlist on the server. Tracks that aren't on it are like
// those whose files are gone: counted, but not listed.
type Playlist struct {
	ID, Name string
	Tracks   []string // IDs
	ReadOnly bool
}

// SetPlaylists sets the playlists.
func (s *Server) SetPlaylists(ps ...Playlist) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists = nil
	for _, p := range ps {
		s.lists = append(s.lists, &p)
	}
}

// Playlist returns the name and the tracks of a playlist, or nil.
func (s *Server) Playlist(id string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.lists {
		if p.ID == id {
			return append([]string{p.Name}, p.Tracks...)
		}
	}
	return nil
}

// playlist answers the methods for playlists like Navidrome: whatever changes
// the list of tracks, except adding, drops those that are gone.
func (s *Server) playlist(w http.ResponseWriter, method string, q url.Values) {
	id := q.Get("id") + q.Get("playlistId")
	i := slices.IndexFunc(s.lists, func(p *Playlist) bool { return p.ID == id })
	if i < 0 && id != "" {
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 70, "message": "Playlist not found"}})
		return
	}
	if i >= 0 && s.lists[i].ReadOnly && method != "getPlaylist" {
		answer(w, "failed", map[string]any{"error": map[string]any{"code": 50, "message": "Not authorized"}})
		return
	}
	songs := map[string]map[string]any{}
	for _, a := range s.albums {
		for _, x := range s.songs(a) {
			songs[x["id"].(string)] = x
		}
	}
	there := func(p *Playlist) (out []string) {
		for _, t := range p.Tracks {
			if songs[t] != nil {
				out = append(out, t)
			}
		}
		return out
	}
	switch method {
	case "getPlaylists":
		ls := []map[string]any{}
		for _, p := range s.lists {
			ls = append(ls, map[string]any{"id": p.ID, "name": p.Name, "owner": User, "readonly": p.ReadOnly, "songCount": len(p.Tracks), "duration": len(p.Tracks) * int(s.length.Seconds())})
		}
		answer(w, "ok", map[string]any{"playlists": map[string]any{"playlist": ls}})
	case "getPlaylist":
		entries := []map[string]any{}
		for _, t := range there(s.lists[i]) {
			entries = append(entries, songs[t])
		}
		answer(w, "ok", map[string]any{"playlist": map[string]any{"id": id, "entry": entries}})
	case "createPlaylist":
		if i < 0 {
			s.lists = append(s.lists, &Playlist{ID: fmt.Sprint("new", len(s.lists)), Name: q.Get("name"), Tracks: q["songId"]})
		} else if len(q["songId"]) > 0 {
			s.lists[i].Tracks = q["songId"]
		}
		answer(w, "ok", nil)
	case "updatePlaylist":
		p := s.lists[i]
		if n := q.Get("name"); n != "" {
			p.Name = n
		}
		if drop := q["songIndexToRemove"]; len(drop) > 0 {
			var left []string
			for j, t := range there(p) {
				if !slices.Contains(drop, strconv.Itoa(j)) {
					left = append(left, t)
				}
			}
			p.Tracks = left
		}
		p.Tracks = append(slices.Clone(p.Tracks), q["songIdToAdd"]...)
		answer(w, "ok", nil)
	case "deletePlaylist":
		s.lists = slices.Delete(s.lists, i, i+1)
		answer(w, "ok", nil)
	}
}
