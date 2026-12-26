// Package config loads and saves idelia's settings.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// TypeSubsonic is a library on a server with the Subsonic API.
const TypeSubsonic = "subsonic"

// Library is one place with music.
type Library struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`

	// For TypeSubsonic. Salt and Token sign in instead of the password.
	URL   string `yaml:"url,omitempty"`
	User  string `yaml:"user,omitempty"`
	Salt  string `yaml:"salt,omitempty"`
	Token string `yaml:"token,omitempty"`
}

// Config is the config file.
type Config struct {
	Theme     string    `yaml:"theme,omitempty"`
	Libraries []Library `yaml:"libraries"`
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
	for i, l := range c.Libraries {
		if l.Type != TypeSubsonic {
			return c, fmt.Errorf("%s: library %d has the unknown type %q", path, i+1, l.Type)
		}
	}
	return c, nil
}

// Save writes the config file in one step, readable by its owner only: it
// gives access to the user's music.
func Save(path string, c Config) error {
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.yaml") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	_, err = tmp.Write(b)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
