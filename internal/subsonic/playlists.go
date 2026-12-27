package subsonic

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

var _ music.Playlists = (*Client)(nil)

type playlistJSON struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Owner     string     `json:"owner"`
	SongCount int        `json:"songCount"`
	Duration  int        `json:"duration"`
	Changed   string     `json:"changed"`
	ReadOnly  *bool      `json:"readonly"` // not all servers have it
	Entry     []songJSON `json:"entry"`
}

// Playlists returns the playlists the user can see, in the server's order.
func (c *Client) Playlists(ctx context.Context) ([]music.Playlist, error) {
	r, err := c.get(ctx, "getPlaylists", nil)
	if err != nil {
		return nil, err
	}
	out := make([]music.Playlist, len(r.Playlists.Playlist))
	for i, p := range r.Playlists.Playlist {
		changed, _ := time.Parse(time.RFC3339, p.Changed)
		readOnly := p.Owner != "" && p.Owner != c.cred.User
		if p.ReadOnly != nil {
			readOnly = *p.ReadOnly
		}
		out[i] = music.Playlist{ID: p.ID, Name: music.Printable(p.Name), Library: c.name, Tracks: p.SongCount,
			Length: time.Duration(p.Duration) * time.Second, Changed: changed, ReadOnly: readOnly}
	}
	return out, nil
}

// PlaylistTracks returns the tracks of a playlist, without those whose files
// are gone.
func (c *Client) PlaylistTracks(ctx context.Context, id string) ([]music.Track, error) {
	r, err := c.get(ctx, "getPlaylist", url.Values{"id": {id}})
	return c.tracks(r.Playlist.Entry), err
}

// CreatePlaylist makes a new playlist.
func (c *Client) CreatePlaylist(ctx context.Context, name string, tracks []string) error {
	_, err := c.post(ctx, "createPlaylist", url.Values{"name": {name}, "songId": tracks})
	return err
}

// AddToPlaylist adds tracks at the end.
func (c *Client) AddToPlaylist(ctx context.Context, id string, tracks []string) error {
	_, err := c.post(ctx, "updatePlaylist", url.Values{"playlistId": {id}, "songIdToAdd": tracks})
	return err
}

// ReplacePlaylist changes the tracks from was to now. The API can't move a
// track, only send the whole list again.
func (c *Client) ReplacePlaylist(ctx context.Context, id string, was, now []string, gone int) error {
	all, err := c.Playlists(ctx)
	if err != nil {
		return err
	}
	ts, err := c.PlaylistTracks(ctx, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(p music.Playlist) bool { return p.ID == id })
	if i < 0 || all[i].Tracks-len(ts) > gone || !slices.EqualFunc(ts, was, func(t music.Track, id string) bool { return t.ID == id }) {
		return music.ErrChanged
	}
	if len(now) > 0 {
		_, err = c.post(ctx, "createPlaylist", url.Values{"playlistId": {id}, "songId": now})
		return err
	}
	// Navidrome takes a list without tracks for no change.
	q := url.Values{"playlistId": {id}}
	for i := range was {
		q.Add("songIndexToRemove", strconv.Itoa(i))
	}
	_, err = c.post(ctx, "updatePlaylist", q)
	return err
}

// RenamePlaylist changes the name.
func (c *Client) RenamePlaylist(ctx context.Context, id, name string) error {
	_, err := c.post(ctx, "updatePlaylist", url.Values{"playlistId": {id}, "name": {name}})
	return err
}

// DeletePlaylist deletes a playlist. The music stays.
func (c *Client) DeletePlaylist(ctx context.Context, id string) error {
	_, err := c.post(ctx, "deletePlaylist", url.Values{"id": {id}})
	return err
}
