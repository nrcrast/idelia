package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.senan.xyz/taglib"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

var ctx = context.Background()

func add(t testing.TB, dir, rel string, tags ...string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, subsonictest.Silence(time.Second), 0o600); err != nil {
		t.Fatal(err)
	}
	if len(tags) == 0 {
		return
	}
	m := map[string][]string{}
	for _, s := range tags {
		k, v, _ := strings.Cut(s, "=")
		m[k] = []string{v}
	}
	if err := taglib.WriteTags(path, m, 0); err != nil {
		t.Fatal(err)
	}
}

// scan returns the shown lists as text: "Artist/Title/year [track titles]".
func scan(t testing.TB, l *Library) (shown []string) {
	t.Helper()
	err := l.Albums(ctx, func(as []music.Album) {
		var out []string
		for _, a := range as {
			ts, err := l.Tracks(ctx, a.ID)
			if err != nil || len(ts) != a.Tracks {
				t.Errorf("tracks of %+v: %v %v", a, ts, err)
			}
			var names []string
			for _, x := range ts {
				names = append(names, x.Title)
			}
			out = append(out, fmt.Sprintf("%s/%s/%d %v", a.Artist, a.Title, a.Year, names))
		}
		slices.Sort(out)
		shown = append(shown, strings.Join(out, "\n"))
	})
	if err != nil {
		t.Fatal(err)
	}
	return shown
}

func TestAlbums(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "b/2.wav", "TITLE=Two", "ARTIST=Björk", "ALBUMARTIST=Björk", "ALBUM=Discs", "DISCNUMBER=1", "TRACKNUMBER=2/2", "DATE=1997-09-22")
	add(t, dir, "b/1.wav", "TITLE=One", "ARTIST=Björk", "ALBUMARTIST=Björk", "ALBUM=Discs", "DISCNUMBER=1", "TRACKNUMBER=1/2", "DATE=1997-09-22")
	add(t, dir, "b/cd2/1.wav", "TITLE=Three", "ARTIST=Björk", "ALBUMARTIST=Björk", "ALBUM=Discs", "DISCNUMBER=2", "DISCSUBTITLE=Live", "TRACKNUMBER=1")
	add(t, dir, "comp/1.wav", "TITLE=C1", "ARTIST=X", "ALBUMARTIST=Various Artists", "ALBUM=Comp", "TRACKNUMBER=1")
	add(t, dir, "comp/2.wav", "TITLE=C2", "ARTIST=Y", "ALBUMARTIST=Various Artists", "ALBUM=Comp", "TRACKNUMBER=2")
	add(t, dir, "loose/1.wav", "TITLE=L1", "ARTIST=X", "ALBUM=Loose", "TRACKNUMBER=1")
	add(t, dir, "loose/2.wav", "TITLE=L2", "ARTIST=Y", "ALBUM=Loose", "TRACKNUMBER=2")
	add(t, dir, "copy a/1.wav", "TITLE=Same", "ARTIST=Z", "ALBUMARTIST=Z", "ALBUM=Twice", "TRACKNUMBER=1")
	add(t, dir, "copy b/1.wav", "TITLE=Same", "ARTIST=Z", "ALBUMARTIST=Z", "ALBUM=Twice", "TRACKNUMBER=1")
	add(t, dir, "No Tags/some song.wav")
	add(t, dir, ".hidden/x.wav")
	add(t, dir, "@eaDir/x.wav")
	if err := os.WriteFile(filepath.Join(dir, "No Tags", "broken.mp3"), []byte("not music"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := New("Music", dir, t.TempDir())
	shown := scan(t, l)
	want := strings.Join([]string{
		"Björk/Discs/1997 [One Two Three]",
		"Unknown artist/No Tags/0 [broken some song]",
		"Various Artists/Comp/0 [C1 C2]",
		"Various Artists/Loose/0 [L1 L2]",
		"Z/Twice/0 [Same]",
		"Z/Twice/0 [Same]",
	}, "\n")
	if got := shown[len(shown)-1]; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	var tr music.Track
	for _, ts := range l.tracks {
		for _, x := range ts {
			if x.Title == "Two" {
				tr = x
			}
			if want := map[bool]string{true: "Live"}[x.Title == "Three"]; x.DiscTitle != want {
				t.Errorf("%s is on a disc called %q", x.Title, x.DiscTitle)
			}
		}
	}
	if tr.Library != "Music" || tr.Format != "WAV" || !tr.Lossless || tr.Length != time.Second || tr.Number != 2 {
		t.Errorf("track %+v", tr)
	}
	if found, err := l.Search(ctx, "bjork  TWO"); err != nil || len(found) != 1 || !reflect.DeepEqual(found[0], tr) {
		t.Errorf("search: %+v %v", found, err)
	}
	if ts, err := l.Tracks(ctx, tr.AlbumID); err != nil || len(ts) != 3 {
		t.Errorf("the track's album: %v %v", ts, err)
	}
	if p, err := l.Source(tr); err != nil || p != filepath.Join(dir, "b/2.wav") {
		t.Errorf("source %q %v", p, err)
	}
	if _, err := l.Source(music.Track{ID: "../x.wav"}); err == nil {
		t.Error("a file outside the folder")
	}
}

func TestSecondStartReadsOnlyChanges(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	add(t, dir, "a/1.wav", "TITLE=One", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=1")
	add(t, dir, "a/2.wav", "TITLE=Two", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=2")
	scan(t, New("M", dir, cache))
	// Put a mark into the index: it stays unless the file is read again.
	l := New("M", dir, cache)
	b, err := os.ReadFile(l.index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.index, []byte(strings.Replace(string(b), `"One"`, `"From the index"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := scan(t, l); len(got) != 1 || got[0] != "X/A/0 [From the index Two]" {
		t.Errorf("nothing changed: %q", got)
	}
	add(t, dir, "a/3.wav", "TITLE=Three", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=3")
	if err := os.Remove(filepath.Join(dir, "a/2.wav")); err != nil {
		t.Fatal(err)
	}
	got := scan(t, New("M", dir, cache))
	if got[0] != "X/A/0 [From the index Two]" || got[len(got)-1] != "X/A/0 [From the index Three]" {
		t.Errorf("one added, one removed: %q", got)
	}
	// A broken index is made again.
	if err := os.WriteFile(l.index, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := scan(t, New("M", dir, cache)); got[len(got)-1] != "X/A/0 [One Three]" {
		t.Errorf("after a broken index: %q", got)
	}
	// A folder that is away, such as an unplugged disk, keeps its index.
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}
	if err := New("M", dir, cache).Albums(ctx, func([]music.Album) { t.Error("showed albums that can't be played") }); err == nil {
		t.Error("no error")
	}
	if err := os.Rename(dir+"-away", dir); err != nil {
		t.Fatal(err)
	}
	if got := scan(t, New("M", dir, cache)); len(got) != 1 {
		t.Errorf("read everything again: %q", got)
	}
}

func TestCheck(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	add(t, home, "Music/x/1.wav")
	if err := os.Mkdir(filepath.Join(home, "Empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"~/Music": "", " " + home + "/Music/ ": "", "~/Empty": "no music files", "~/None": "doesn't exist", "~/Music/x/1.wav": "not a folder", "": "enter the folder",
	} {
		got, err := Check(ctx, in)
		if want == "" && (err != nil || got != filepath.Join(home, "Music")) || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

func TestTenThousandFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	dir, cache := t.TempDir(), t.TempDir()
	add(t, dir, "x.wav", "ALBUM=A", "ALBUMARTIST=X", "TITLE=T")
	b, err := os.ReadFile(filepath.Join(dir, "x.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "x.wav")); err != nil {
		t.Fatal(err)
	}
	for i := range 10000 {
		d := filepath.Join(dir, fmt.Sprint(i/10))
		if i%10 == 0 {
			if err := os.Mkdir(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(d, fmt.Sprint(i, ".wav")), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, what := range []string{"first", "second"} {
		begin, first, n := time.Now(), time.Duration(0), 0
		if err := New("M", dir, cache).Albums(ctx, func(as []music.Album) {
			if n == 0 {
				first = time.Since(begin)
			}
			n = len(as)
		}); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s scan: %s, shown after %s", what, time.Since(begin).Round(time.Millisecond), first.Round(time.Millisecond))
		if n != 1000 {
			t.Errorf("%d albums", n)
		}
	}
}

// An unmounted drive leaves an empty folder behind.
func TestDriveGone(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	music_ := filepath.Join(dir, "music")
	add(t, music_, "a/1.wav", "TITLE=One", "ALBUM=A", "ALBUMARTIST=X")
	scan(t, New("L", music_, cache))
	if err := errors.Join(os.Rename(music_, dir+"/away"), os.Mkdir(music_, 0o700)); err != nil {
		t.Fatal(err)
	}
	l := New("L", music_, cache)
	before, err := os.ReadFile(l.index)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Albums(ctx, func([]music.Album) {}); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("scan: %v", err)
	}
	if _, err := l.Source(music.Track{ID: "a/1.wav"}); !errors.Is(err, music.ErrUnreachable) {
		t.Errorf("source: %v", err)
	}
	if after, _ := os.ReadFile(l.index); string(after) != string(before) {
		t.Error("the index was changed")
	}
	if err := errors.Join(os.Remove(music_), os.Rename(dir+"/away", music_)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Source(music.Track{ID: "a/1.wav"}); err != nil {
		t.Errorf("back: %v", err)
	}
	if _, err := l.Source(music.Track{ID: "a/2.wav"}); err == nil || errors.Is(err, music.ErrUnreachable) {
		t.Errorf("a single file gone: %v", err)
	}
}

// A folder that can't be read keeps what is known of it.
func TestUnreadableFolder(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	dir, cache := t.TempDir(), t.TempDir()
	add(t, dir, "a/1.wav", "TITLE=One", "ALBUM=A", "ALBUMARTIST=X")
	add(t, dir, "b/1.wav", "TITLE=Two", "ALBUM=B", "ALBUMARTIST=X")
	l := New("L", dir, cache)
	scan(t, l)
	if err := os.Chmod(dir+"/b", 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir+"/b", 0o700) //nolint
	n := 0
	if err := l.Albums(ctx, func(as []music.Album) { n = len(as) }); err != nil || n != 2 {
		t.Errorf("%d albums, %v", n, err)
	}
}

func TestGenres(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "a/1.wav", "TITLE=1", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=1", "GENRE=Folk")
	add(t, dir, "a/2.wav", "TITLE=2", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=2", "GENRE=Country")
	add(t, dir, "a/3.wav", "TITLE=3", "ALBUM=A", "ALBUMARTIST=X", "TRACKNUMBER=3", "GENRE=Folk")
	cache := t.TempDir()
	for range 2 { // the second time from the index
		var got []music.Album
		if err := New("L", dir, cache).Albums(ctx, func(as []music.Album) { got = as }); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || strings.Join(got[0].Genres, ", ") != "Folk, Country" {
			t.Errorf("%+v", got)
		}
	}
}

func TestCover(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "a/1.wav", "TITLE=One")
	l := New("Disk", dir, filepath.Join(t.TempDir(), "i"))
	get := func() string { b, _ := l.Cover(ctx, music.Track{ID: "a/1.wav"}); return string(b) }
	if get() != "" {
		t.Error("a cover from nowhere")
	}
	if err := taglib.WriteImage(filepath.Join(dir, "a/1.wav"), []byte("\x89PNG\r\n\x1a\ninside")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(get(), "inside") {
		t.Errorf("%q", get())
	}
	for _, n := range []string{"back.jpg", "Folder.JPG", "cover.png"} {
		if err := os.WriteFile(filepath.Join(dir, "a", n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
		if want := map[string]string{"back.jpg": "inside", "Folder.JPG": "Folder.JPG", "cover.png": "cover.png"}[n]; !strings.HasSuffix(get(), want) {
			t.Errorf("%q, want %s", get(), want)
		}
	}
	if _, err := l.Cover(ctx, music.Track{ID: "../x.wav"}); err == nil {
		t.Error("left the folder")
	}
}

func TestLyrics(t *testing.T) {
	dir := t.TempDir()
	add(t, dir, "a/1.wav", "TITLE=One")
	l := New("Disk", dir, filepath.Join(t.TempDir(), "i"))
	get := func() string {
		got, err := l.Lyrics(ctx, music.Track{ID: "a/1.wav"})
		if err != nil {
			t.Fatal(err)
		}
		if got == nil {
			return ""
		}
		return got.Lines[0].Text
	}
	if s := get(); s != "" {
		t.Errorf("%q from nowhere", s)
	}
	if err := taglib.WriteTags(filepath.Join(dir, "a/1.wav"), map[string][]string{taglib.Lyrics: {"From the tags\nMore"}}, 0); err != nil {
		t.Fatal(err)
	}
	if s := get(); s != "From the tags" {
		t.Errorf("%q", s)
	}
	beside := filepath.Join(dir, "a/1.lrc")
	for text, want := range map[string]string{"\n": "From the tags", "[00:01.00]Beside": "Beside"} {
		if err := os.WriteFile(beside, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if s := get(); s != want {
			t.Errorf("%q, want %q", s, want)
		}
	}
	if _, err := l.Lyrics(ctx, music.Track{ID: "../x.wav"}); err == nil {
		t.Error("left the folder")
	}
}
