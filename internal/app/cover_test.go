package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

type fakeCovers struct {
	music.Library
	b     []byte
	err   error
	asked int
}

func (f *fakeCovers) Name() string { return "Far" }
func (f *fakeCovers) Local() bool  { return false }
func (f *fakeCovers) Cover(context.Context, music.Track) ([]byte, error) {
	f.asked++
	return f.b, f.err
}

func picture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 50, 50))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCoversAreKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "covers")
	f := &fakeCovers{b: picture(t)}
	c := covers{dir, &sources{libs: map[string]music.Library{"Far": f}}}
	get := func(album string) error {
		_, err := c.get(context.Background(), music.Track{ID: "t", AlbumID: album, Library: "Far"})
		return err
	}
	for range 3 {
		if err := get("a"); err != nil {
			t.Fatal(err)
		}
	}
	if f.asked != 1 {
		t.Errorf("asked %d times", f.asked)
	}
	// Broken ones on disk are asked for again, and broken ones from the
	// server aren't kept.
	es, _ := os.ReadDir(dir)
	if err := os.WriteFile(filepath.Join(dir, es[0].Name()), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := get("a"); err != nil || f.asked != 2 {
		t.Errorf("%v, asked %d times", err, f.asked)
	}
	f.b = []byte("<html>")
	if get("b") == nil {
		t.Error("showed a page")
	}
	f.err = errors.New("no")
	if get("c") == nil {
		t.Error("no error")
	}
	if es, _ = os.ReadDir(dir); len(es) != 1 {
		t.Errorf("%d kept", len(es))
	}
	if _, err := c.get(context.Background(), music.Track{Library: "Gone"}); err == nil {
		t.Error("found a cover without a library")
	}

	// The oldest go when there are too many.
	for i := range maxCovers + 20 {
		p := filepath.Join(dir, fmt.Sprint("old", i))
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Duration(i+1) * time.Hour)
		_ = os.Chtimes(p, at, at)
	}
	f.b, f.err = picture(t), nil
	if err := get("d"); err != nil {
		t.Fatal(err)
	}
	es, _ = os.ReadDir(dir)
	if len(es) != maxCovers {
		t.Errorf("%d kept", len(es))
	}
	if _, err := os.Stat(filepath.Join(dir, "old0")); err != nil {
		t.Error("removed a new one")
	}
	if n := f.asked; get("d") != nil || f.asked != n {
		t.Error("the last one wasn't kept")
	}
}
