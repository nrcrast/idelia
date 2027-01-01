package ui

import (
	"context"
	"testing"

	"github.com/nrcrast/idelia/internal/music"
)

// scanned is a server that says when it has scanned its files.
type scanned struct {
	music.Library
	last   string
	albums []music.Album
}

func (s *scanned) Name() string                             { return "Far" }
func (s *scanned) LastScan(context.Context) (string, error) { return s.last, nil }
func (s *scanned) Albums(_ context.Context, show func([]music.Album)) error {
	show(s.albums)
	return nil
}

// A scan that ends between reading the albums and the first answer about scans
// isn't missed: then it isn't known which of them the albums are from.
func TestScanAtTheStart(t *testing.T) {
	for _, read := range []bool{true, false} {
		lib := &scanned{last: "one", albums: []music.Album{{ID: "new", Title: "New", Artist: "A"}}}
		sh := &shelf{lib: lib, loading: !read} // without the new album
		look := func() checkedScanMsg {
			t.Helper()
			m, ok := (&App{shelves: []*shelf{sh}}).check()().(checkedScanMsg)
			if !ok {
				t.Fatal("nothing is asked")
			}
			sh.noted(m)
			return m
		}
		if m := look(); m.isNew {
			t.Error("read twice at every start")
		}
		sh.loading = false
		if m := look(); m.isNew != read {
			t.Errorf("already read: %v, read again: %v", read, m.isNew)
		}
		if m := look(); m.isNew {
			t.Error("read again without a scan")
		}
	}
}
