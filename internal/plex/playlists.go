package plex

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

var _ music.Playlists = (*Client)(nil)

// Playlists returns the user's playlists with music. Smart ones, which Plex
// fills by rules, can't be changed.
func (c *Client) Playlists(ctx context.Context) ([]music.Playlist, error) {
	ms, _, err := c.all(ctx, "/playlists", url.Values{"playlistType": {"audio"}, "type": {"15"}})
	if err != nil {
		return nil, err
	}
	out := make([]music.Playlist, len(ms))
	for i, m := range ms {
		out[i] = music.Playlist{ID: m.Key, Name: music.Printable(m.Title), Library: c.name, Tracks: m.Leaves,
			Length: time.Duration(m.Duration) * time.Millisecond, Changed: date(m.Updated), ReadOnly: bool(m.Smart)}
	}
	return out, nil
}

// all reads a long list page by page. total is what the server counts.
func (c *Client) all(ctx context.Context, path string, q url.Values) (out []metadata, total int, err error) {
	for {
		r, err := c.page(ctx, path, q, len(out), pageSize)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r.Metadata...)
		if len(r.Metadata) == 0 || len(out) >= r.Total {
			return out, max(r.Total, len(out)), nil
		}
	}
}

// PlaylistTracks returns the tracks of a playlist.
func (c *Client) PlaylistTracks(ctx context.Context, id string) ([]music.Track, error) {
	ms, err := c.items(ctx, id)
	if err != nil {
		return nil, err
	}
	return c.tracks(ctx, ms)
}

func (c *Client) items(ctx context.Context, id string) ([]metadata, error) {
	id, err := number(id)
	if err != nil {
		return nil, err
	}
	ms, _, err := c.all(ctx, "/playlists/"+id+"/items", nil)
	return ms, err
}

// uri is how Plex names tracks that go into a playlist.
func (c *Client) uri(tracks []string) (string, error) {
	for _, id := range tracks {
		if _, err := number(id); err != nil {
			return "", err
		}
	}
	return "server://" + c.access.host + "/" + whole + "/library/metadata/" + strings.Join(tracks, ","), nil
}

// CreatePlaylist makes a new playlist. Plex makes none without tracks, so an
// empty one begins with some track, which is taken out again.
func (c *Client) CreatePlaylist(ctx context.Context, name string, tracks []string) error {
	first := tracks[:min(len(tracks), batch)]
	if len(tracks) == 0 {
		any, err := c.Random(ctx, 1)
		if err != nil {
			return err
		}
		if len(any) == 0 {
			return errors.New("Plex can't make a playlist while there is no music")
		}
		first = []string{any[0].ID}
	}
	uri, err := c.uri(first)
	if err != nil {
		return err
	}
	r, err := c.call(ctx, http.MethodPost, "/playlists", url.Values{"type": {"audio"}, "smart": {"0"}, "title": {name}, "uri": {uri}}, nil)
	if err != nil || len(tracks) == len(first) {
		return err
	}
	if len(r.Metadata) == 0 {
		return errors.New("the server didn't say where the new playlist is")
	}
	id, err := number(r.Metadata[0].Key)
	if err != nil {
		return err
	}
	if len(tracks) == 0 {
		_, err := c.call(ctx, http.MethodDelete, "/playlists/"+id+"/items", nil, nil)
		return err
	}
	return c.AddToPlaylist(ctx, id, tracks[len(first):])
}

// AddToPlaylist adds tracks at the end. Plex leaves out those that are in the
// playlist already.
func (c *Client) AddToPlaylist(ctx context.Context, id string, tracks []string) error {
	id, err := number(id)
	if err != nil {
		return err
	}
	for part := range slices.Chunk(tracks, batch) {
		uri, err := c.uri(part)
		if err != nil {
			return err
		}
		if _, err := c.call(ctx, http.MethodPut, "/playlists/"+id+"/items", url.Values{"uri": {uri}}, nil); err != nil {
			return err
		}
	}
	return nil
}

// ReplacePlaylist changes the tracks from was to now. Plex has no call for a
// whole list, so this adds, moves and then takes out single tracks. If it stops
// on the way, nothing is lost, and neither are tracks that Plex only counts,
// unless the list becomes empty.
func (c *Client) ReplacePlaylist(ctx context.Context, id string, was, now []string, gone int) error {
	id, err := number(id)
	if err != nil {
		return err
	}
	for _, x := range now {
		if _, err := number(x); err != nil {
			return err
		}
	}
	one, err := c.get(ctx, "/playlists/"+id, nil)
	if err != nil {
		return err
	}
	items, err := c.items(ctx, id)
	if err != nil {
		return err
	}
	there, err := c.full(ctx, numbers(items))
	if err != nil {
		return err
	}
	if len(one.Metadata) != 1 || bool(one.Metadata[0].Smart) || len(now) == 0 && one.Metadata[0].Leaves-len(there) > gone ||
		!slices.EqualFunc(there, was, func(m metadata, id string) bool { return m.Key == id }) {
		return music.ErrChanged
	}
	path := "/playlists/" + id + "/items"
	if len(now) == 0 {
		_, err := c.call(ctx, http.MethodDelete, path, nil, nil)
		return err
	}
	_, missing, _ := match(items, now)
	if len(missing) > 0 {
		if err := c.AddToPlaylist(ctx, id, missing); err != nil {
			return err
		}
		if items, err = c.items(ctx, id); err != nil {
			return err
		}
	}
	placed, missing, rest := match(items, now)
	if len(missing) > 0 {
		return errors.New("Plex has each track only once in a playlist")
	}
	stay := rising(placed)
	for i, at := range placed {
		if stay[i] {
			continue
		}
		q := url.Values{}
		if i > 0 {
			q.Set("after", items[placed[i-1]].item())
		}
		if _, err := c.call(ctx, http.MethodPut, path+"/"+items[at].item()+"/move", q, nil); err != nil {
			return err
		}
	}
	for _, at := range rest {
		if _, err := c.call(ctx, http.MethodDelete, path+"/"+items[at].item(), nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func (m metadata) item() string { return strconv.FormatInt(m.Item, 10) }

// match finds for each track that is wanted an item of the playlist. It
// returns their places, the tracks without one, and the places that are left.
func match(items []metadata, want []string) (places []int, missing []string, rest []int) {
	by := map[string][]int{}
	for i, m := range items {
		by[m.Key] = append(by[m.Key], i)
	}
	used := make([]bool, len(items))
	for _, k := range want {
		if len(by[k]) == 0 {
			missing = append(missing, k)
			continue
		}
		at := by[k][0]
		by[k] = by[k][1:]
		used[at] = true
		places = append(places, at)
	}
	for i := range items {
		if !used[i] {
			rest = append(rest, i)
		}
	}
	return places, missing, rest
}

// rising reports which of the numbers belong to a longest rising row of them.
// These items can stay where they are while the others move.
func rising(ns []int) []bool {
	var ends []int // where the best row of each length ends
	before := make([]int, len(ns))
	for i, n := range ns {
		at, _ := slices.BinarySearchFunc(ends, n, func(e, n int) int { return ns[e] - n })
		before[i] = -1
		if at > 0 {
			before[i] = ends[at-1]
		}
		if at == len(ends) {
			ends = append(ends, i)
		} else {
			ends[at] = i
		}
	}
	out := make([]bool, len(ns))
	if len(ends) > 0 {
		for i := ends[len(ends)-1]; i >= 0; i = before[i] {
			out[i] = true
		}
	}
	return out
}

// RenamePlaylist changes the name.
func (c *Client) RenamePlaylist(ctx context.Context, id, name string) error {
	return c.playlist(ctx, http.MethodPut, id, url.Values{"title": {name}})
}

// DeletePlaylist deletes a playlist. The music stays.
func (c *Client) DeletePlaylist(ctx context.Context, id string) error {
	return c.playlist(ctx, http.MethodDelete, id, nil)
}

func (c *Client) playlist(ctx context.Context, verb, id string, q url.Values) error {
	id, err := number(id)
	if err != nil {
		return err
	}
	_, err = c.call(ctx, verb, "/playlists/"+id, q, nil)
	return err
}
