package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/music"
)

// maxCovers is how many covers are kept on disk.
const maxCovers = 300

// covers reads the covers of albums, and keeps those from servers.
type covers struct {
	dir  string
	from *sources
}

type coverer interface {
	Cover(ctx context.Context, t music.Track) ([]byte, error)
}

func (c covers) get(ctx context.Context, t music.Track) (image.Image, error) {
	c.from.mu.Lock()
	l := c.from.libs[t.Library]
	c.from.mu.Unlock()
	lib, ok := l.(coverer)
	if !ok {
		return nil, errors.New("this library has no covers")
	}
	if l.Local() {
		b, err := lib.Cover(ctx, t)
		if err != nil {
			return nil, err
		}
		return cover.Decode(b)
	}
	sum := sha256.Sum256([]byte(t.Library + "\x00" + cmp.Or(t.AlbumID, t.ID)))
	path := filepath.Join(c.dir, hex.EncodeToString(sum[:16]))
	if b, err := os.ReadFile(path); err == nil {
		if img, err := cover.Decode(b); err == nil {
			return img, nil
		}
	}
	b, err := lib.Cover(ctx, t)
	if err != nil {
		return nil, err
	}
	img, err := cover.Decode(b)
	if err != nil {
		return nil, err
	}
	c.keep(path, b) // without it, it is asked for again
	return img, nil
}

// keep writes a cover, and removes the oldest if there are too many.
func (c covers) keep(path string, b []byte) {
	if os.MkdirAll(c.dir, 0o700) != nil || writeFile(path, b) != nil {
		return
	}
	es, err := os.ReadDir(c.dir)
	if err != nil || len(es) <= maxCovers {
		return
	}
	var all []fs.FileInfo
	for _, e := range es {
		if i, err := e.Info(); err == nil && i.Mode().IsRegular() {
			all = append(all, i)
		}
	}
	slices.SortFunc(all, func(a, b fs.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	for _, i := range all[min(maxCovers, len(all)):] {
		_ = os.Remove(filepath.Join(c.dir, i.Name()))
	}
}
