package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/nrcrast/idelia/internal/music"
)

// loadStations returns the stations on Home, and a function to save them. A
// file that can't be read is left as it is.
func loadStations(path string) ([]music.Station, func([]music.Station) error) {
	var ss []music.Station
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &ss)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, func([]music.Station) error { return errors.New(path + " can't be read") }
	}
	return ss, func(ss []music.Station) error {
		b, err := json.Marshal(ss)
		if err != nil {
			return err
		}
		return writeFile(path, b)
	}
}
