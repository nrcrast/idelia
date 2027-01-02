// Package config loads and saves idelia's settings.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/nrcrast/idelia/internal/file"
)

// The kinds of libraries.
const (
	TypeSubsonic = "subsonic" // on a server with the Subsonic API
	TypePlex     = "plex"     // on a Plex Media Server
	TypeFolder   = "folder"   // in a folder on this machine
)

// Suggestions is how the user tuned them. The zero value has the defaults.
type Suggestions struct {
	Taste     int      `yaml:"taste,omitempty"` // 1 for what was played lately, to 5 for the past; default 3
	Fame      int      `yaml:"fame,omitempty"`  // 1 for famous artists, to 5 for rare ones; default 3
	Without   []string `yaml:"without,omitempty"`
	Days      int      `yaml:"days,omitempty"` // how far new releases go back; default 60
	OnlyOut   bool     `yaml:"only_out,omitempty"`
	OnlyLiked bool     `yaml:"only_liked,omitempty"`
	Singles   bool     `yaml:"singles,omitempty"`
	// HandOver is a command with its arguments that gets the week's tracks and
	// the wishlist on its input, as JSON.
	HandOver []string `yaml:"hand_over,omitempty,flow"`
}

// Library is one place with music.
type Library struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`

	// For TypePlex. Host is the server's ID. Device is what Plex calls this one, and Key proves that it
	// is the same. They are as good as the password.
	Host   string `yaml:"host,omitempty"`
	Device string `yaml:"device,omitempty"`
	Key    string `yaml:"key,omitempty"`

	// For TypeSubsonic. Salt and Token sign in instead of the password.
	// TypePlex has a URL and a Folder, too.
	URL   string `yaml:"url,omitempty"`
	User  string `yaml:"user,omitempty"`
	Salt  string `yaml:"salt,omitempty"`
	Token string `yaml:"token,omitempty"`
	// Folder is the name of one of the server's own libraries; empty for all.
	Folder string `yaml:"folder,omitempty"`

	// For TypeFolder.
	Path string `yaml:"path,omitempty"`

	// Apart keeps the library out of everything mixed. What is in it is to be
	// tried, and doesn't count as owned.
	Apart bool `yaml:"apart,omitempty"`
}

// Server is where the idelia server is, and what gives this device access.
type Server struct {
	URL string `yaml:"url,omitempty"`
	Key string `yaml:"key,omitempty"`
}

// Config is the config file.
type Config struct {
	Theme string `yaml:"theme,omitempty"`
	// PreferCopy says which copy of an album plays when several libraries
	// have it: "lossless" (the default), "local" or "server".
	PreferCopy string `yaml:"prefer_copy,omitempty"`
	// Order is how albums are listed: "artist" (the default), "title",
	// "year", "added" or "changed".
	Order string `yaml:"order,omitempty"`
	// ShuffleShortest is how many seconds a track has at least to be played
	// when everything is shuffled; 0 for any. Default 60.
	ShuffleShortest *int `yaml:"shuffle_shortest,omitempty"`
	// MixBatch is how many tracks a shuffle of everything or a radio adds at a
	// time, MixAhead how many are at least there after the current one. 0 is
	// the default.
	MixBatch int `yaml:"mix_batch,omitempty"`
	MixAhead int `yaml:"mix_ahead,omitempty"`
	// ReplayGain is "off" (the default), "auto", "track" or "album", and
	// ReplayGainBoost how many decibels louder everything is then.
	ReplayGain      string `yaml:"replay_gain,omitempty"`
	ReplayGainBoost int    `yaml:"replay_gain_boost,omitempty"`
	// Covers is "pictures", "coarse" or "off"; by default whatever the
	// terminal can do.
	Covers string `yaml:"covers,omitempty"`
	// GuitarTabs is where tabs are searched for: "ultimate-guitar" (the
	// default) or "songsterr".
	GuitarTabs string `yaml:"guitar_tabs,omitempty"`
	// View is the name of the library shown; empty for all of them.
	View      string    `yaml:"view,omitempty"`
	Libraries []Library `yaml:"libraries"`
	// Suggestions tune the lists of new music.
	Suggestions Suggestions `yaml:"suggestions,omitempty"`
	// Server is the idelia server that this device shares things through.
	Server Server `yaml:"server,omitempty"`
	// QobuzStore is the part of Qobuz's addresses for a country. Default
	// "us-en".
	QobuzStore string `yaml:"qobuz_store,omitempty"`
	// ListenBrainz is the user name there. Without it, nothing is asked.
	ListenBrainz string `yaml:"listenbrainz,omitempty"`
}

// DefaultPath returns $XDG_CONFIG_HOME/idelia/config.yaml, or
// ~/.config/idelia/config.yaml.
func DefaultPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("can't find the home directory; set XDG_CONFIG_HOME")
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "idelia", "config.yaml"), nil
}

// Load reads the config file. A missing file gives an empty Config.
func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s can't be read: %w", path, err)
	}
	names := map[string]bool{}
	for i, l := range c.Libraries {
		if l.Type != TypeSubsonic && l.Type != TypePlex && l.Type != TypeFolder {
			return c, fmt.Errorf("%s: library %d has the unknown type %q", path, i+1, l.Type)
		}
		if l.Name == "" || names[l.Name] {
			return c, fmt.Errorf("%s: library %d needs a name of its own", path, i+1)
		}
		names[l.Name] = true
	}
	return c, nil
}

// FreeName returns name, with a number if a library has it already.
func (c Config) FreeName(name string) string {
	free := name
	for n := 2; slices.ContainsFunc(c.Libraries, func(l Library) bool { return l.Name == free }); n++ {
		free = fmt.Sprintf("%s %d", name, n)
	}
	return free
}

// Save writes the config file in one step, readable by its owner only: it
// gives access to the user's music.
func Save(path string, c Config) error {
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return file.Write(path, b)
}
