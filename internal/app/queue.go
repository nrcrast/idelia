package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/nrcrast/idelia/internal/player"
)

// queuePath returns $XDG_STATE_HOME/idelia/queue.json, or
// ~/.local/state/idelia/queue.json.
func queuePath() (string, error) { return statePath("queue.json") }

func statePath(name string) (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("can't find the home directory; set XDG_STATE_HOME")
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "idelia", name), nil
}

// loadQueue returns what was saved, or an empty queue at full volume.
func loadQueue(path string) player.Saved {
	none := player.Saved{Volume: player.MaxVolume}
	s := none
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return none
	}
	return s
}

// saveQueue writes the queue in one step. It holds no credentials: they are
// added when a track is opened.
func saveQueue(path string, s player.Saved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

// writeFile writes a file in one step, readable by its owner only.
func writeFile(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	_, err = tmp.Write(b)
	// Some systems, such as Synology's, give new files the folder's rights.
	if err = errors.Join(err, tmp.Chmod(0o600), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
