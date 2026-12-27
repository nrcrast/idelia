package music

import (
	"context"
	"errors"
	"time"
)

// Playlist is a list of tracks that a server keeps.
type Playlist struct {
	ID      string // unique in its library
	Name    string
	Library string
	Tracks  int // also counts those whose files are gone
	Length  time.Duration
	Changed time.Time
	// ReadOnly means that the server doesn't let the user change it.
	ReadOnly bool
}

// ErrChanged means that a playlist isn't what it was when it was read.
var ErrChanged = errors.New("it was changed somewhere else meanwhile")

// Playlists is a library that keeps playlists. Tracks are given by their IDs.
type Playlists interface {
	Library
	Playlists(ctx context.Context) ([]Playlist, error)
	// PlaylistTracks leaves out tracks whose files are gone.
	PlaylistTracks(ctx context.Context, id string) ([]Track, error)
	CreatePlaylist(ctx context.Context, name string, tracks []string) error
	AddToPlaylist(ctx context.Context, id string, tracks []string) error
	// ReplacePlaylist changes the tracks of a playlist from was to now. Tracks
	// whose files are gone are lost with that. It fails with ErrChanged if
	// the playlist isn't was, or more than gone would be lost.
	ReplacePlaylist(ctx context.Context, id string, was, now []string, gone int) error
	RenamePlaylist(ctx context.Context, id, name string) error
	DeletePlaylist(ctx context.Context, id string) error
}
