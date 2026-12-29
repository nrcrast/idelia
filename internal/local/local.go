// Package local is a library made of a folder with music files. It only ever
// reads the files.
package local

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.senan.xyz/taglib"

	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/lyrics"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	unknownArtist = "Unknown artist"
	various       = "Various Artists"

	// showEvery is how often a first scan shows what it has found.
	showEvery = time.Second

	indexVersion = 3 // since titles of discs are read
)

var extensions = map[string]bool{".flac": true, ".mp3": true, ".m4a": true, ".ogg": true, ".oga": true, ".opus": true, ".wav": true}

// Library is a folder with music. It is safe for concurrent use.
type Library struct {
	name, dir, index string

	scanning sync.Mutex // one scan at a time

	mu     sync.Mutex
	files  map[string]file // by path below dir; nil until read
	tracks map[string][]music.Track
}

var _ music.Library = (*Library)(nil)

// file is what the index holds about one file.
type file struct {
	Size int64 `json:"size"`
	Mod  int64 `json:"mod"`

	Title       string        `json:"title,omitempty"`
	Artist      string        `json:"artist,omitempty"`
	Album       string        `json:"album,omitempty"`
	AlbumArtist string        `json:"albumArtist,omitempty"`
	Release     string        `json:"release,omitempty"` // MusicBrainz's ID
	Compilation bool          `json:"compilation,omitempty"`
	Year        int           `json:"year,omitempty"`
	Genres      []string      `json:"genres,omitempty"`
	Disc        int           `json:"disc,omitempty"`
	DiscTitle   string        `json:"discTitle,omitempty"`
	Number      int           `json:"number,omitempty"`
	Length      time.Duration `json:"length,omitempty"`
	Lossless    bool          `json:"lossless,omitempty"`
}

type indexFile struct {
	Version int             `json:"version"`
	Dir     string          `json:"dir"`
	Files   map[string]file `json:"files"`
}

// New returns the library in dir, which Check must accept. What is read from
// the files is kept in cacheDir.
func New(name, dir, cacheDir string) *Library {
	sum := sha256.Sum256([]byte(dir))
	return &Library{name: name, dir: dir, index: filepath.Join(cacheDir, "folder-"+hex.EncodeToString(sum[:8])+".json")}
}

// Check returns the full path of the folder a user typed, if it has music.
func Check(ctx context.Context, dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", errors.New("enter the folder with your music")
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, dir[1:])
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := isDir(dir); err != nil {
		return "", err
	}
	found := errors.New("found")
	err = walk(ctx, dir, func(string, fs.DirEntry) error { return found }, func(string) {})
	switch {
	case errors.Is(err, found):
		return dir, nil
	case err != nil:
		return "", err
	}
	return "", errors.New("there are no music files in that folder")
}

func isDir(dir string) error {
	switch i, err := os.Stat(dir); {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("that folder doesn't exist")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("that folder can't be opened: permission denied")
	case err != nil:
		return err
	case !i.IsDir():
		return errors.New("that is a file, not a folder")
	}
	return nil
}

// walk calls f with the path below dir of every music file. Hidden folders,
// the ones a NAS makes for itself, and folders that can't be read are left
// out; lost is called with the path of each that can't be read.
func walk(ctx context.Context, dir string, f func(rel string, d fs.DirEntry) error, lost func(rel string)) error {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == root {
				return err
			}
			if rel, err := filepath.Rel(root, path); err == nil {
				lost(rel)
			}
			return nil
		}
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || name == "#recycle") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !extensions[strings.ToLower(filepath.Ext(name))] {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return f(rel, d)
	})
}

// Name returns the library's name.
func (l *Library) Name() string { return l.name }

// Local reports that the music is on this machine.
func (l *Library) Local() bool { return true }

// Tracks returns the tracks of an album, by disc and number.
func (l *Library) Tracks(_ context.Context, albumID string) ([]music.Track, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts, ok := l.tracks[albumID]
	if !ok {
		return nil, errors.New("the album isn't in the folder any more")
	}
	return slices.Clone(ts), nil
}

// Search returns the tracks that have every word of the text in their title,
// artist or album.
func (l *Library) Search(_ context.Context, text string) ([]music.Track, error) {
	words := strings.Fields(music.Fold(text))
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []music.Track
	for _, ts := range l.tracks {
		for _, t := range ts {
			if music.Matches(words, t.Title, t.Artist, t.Album) {
				found = append(found, t)
			}
		}
	}
	slices.SortFunc(found, func(a, b music.Track) int { return cmp.Compare(a.ID, b.ID) })
	return found[:min(len(found), 100)], nil
}

// Random returns up to n tracks chosen by chance.
func (l *Library) Random(_ context.Context, n int) ([]music.Track, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var all []music.Track
	for _, ts := range l.tracks {
		all = append(all, ts...)
	}
	rand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	return all[:min(n, len(all))], nil
}

// Source returns the path of a track's file.
func (l *Library) Source(t music.Track) (string, error) {
	if !filepath.IsLocal(t.ID) {
		return "", errors.New("that file isn't in the folder")
	}
	path := filepath.Join(l.dir, t.ID)
	switch _, err := os.Stat(path); {
	case errors.Is(err, fs.ErrNotExist):
		if err := l.Check(context.Background()); err != nil {
			return "", err
		}
		return "", errors.New("the file is gone")
	case errors.Is(err, fs.ErrPermission):
		return "", errors.New("the file can't be opened: permission denied")
	case err != nil:
		return "", music.Unreachable("the folder can't be read")
	}
	return path, nil
}

// Cover returns the picture of a track's album: from its folder, or from the
// file itself.
func (l *Library) Cover(_ context.Context, t music.Track) ([]byte, error) {
	path, err := l.Source(t)
	if err != nil {
		return nil, err
	}
	es, _ := os.ReadDir(filepath.Dir(path))
	best, name := len(covers), ""
	for _, e := range es {
		base, ext, _ := strings.Cut(strings.ToLower(e.Name()), ".")
		if i := slices.Index(covers, base); i >= 0 && i < best && slices.Contains([]string{"jpg", "jpeg", "png", "webp", "gif"}, ext) {
			best, name = i, e.Name()
		}
	}
	if name != "" {
		file := filepath.Join(filepath.Dir(path), name)
		if i, err := os.Stat(file); err == nil && i.Mode().IsRegular() && i.Size() <= cover.MaxBytes {
			if b, err := os.ReadFile(file); err == nil {
				return b, nil
			}
		}
	}
	b, err := taglib.ReadImage(path)
	if err != nil || len(b) == 0 {
		return nil, errors.New("there is no cover")
	}
	return b, nil
}

// Lyrics returns the words of a track, or nil: from a file beside it that ends
// in .lrc, or from its tags.
func (l *Library) Lyrics(_ context.Context, t music.Track) (*lyrics.Lyrics, error) {
	path, err := l.Source(t)
	if err != nil {
		return nil, err
	}
	beside := strings.TrimSuffix(path, filepath.Ext(path))
	for _, ext := range []string{".lrc", ".LRC"} {
		if i, err := os.Stat(beside + ext); err != nil || !i.Mode().IsRegular() || i.Size() > lyrics.MaxBytes {
			continue
		}
		if b, err := os.ReadFile(beside + ext); err == nil {
			if got := lyrics.Parse(string(b)); got != nil {
				return got, nil
			}
		}
	}
	tags, err := taglib.ReadTags(path)
	if err != nil {
		return nil, nil // it plays, but tells nothing
	}
	var best *lyrics.Lyrics
	for _, name := range []string{"SYNCEDLYRICS", taglib.Lyrics, "UNSYNCEDLYRICS"} {
		for _, text := range tags[name] {
			if got := lyrics.Parse(text); got != nil && (best == nil || got.Timed && !best.Timed) {
				best = got
			}
		}
	}
	return best, nil
}

// covers are the names of pictures of an album, the best one first.
var covers = []string{"cover", "folder", "front"}

// errEmpty is about a folder that had music. An unmounted drive leaves an
// empty one behind.
var errEmpty = music.Unreachable("the folder is empty; is its drive connected?")

// Check returns why the folder can't be used, or nil.
func (l *Library) Check(context.Context) error {
	if err := isDir(l.dir); err != nil {
		return music.Unreachable(err.Error())
	}
	d, err := os.Open(l.dir)
	if err != nil {
		return music.Unreachable("the folder can't be read")
	}
	defer d.Close()
	switch _, err := d.Readdirnames(1); {
	case errors.Is(err, io.EOF):
		return errEmpty
	case err != nil:
		return music.Unreachable("the folder can't be read")
	}
	return nil
}

// Albums shows what is known from last time at once, then reads the files
// that are new or have changed.
func (l *Library) Albums(ctx context.Context, show func([]music.Album)) error {
	l.scanning.Lock()
	defer l.scanning.Unlock()
	if err := isDir(l.dir); err != nil {
		return err
	}
	if l.files == nil {
		l.files = l.load()
	}
	show(l.group())

	seen := map[string]bool{}
	var unread []string // folders and files that are there but can't be read
	type job struct {
		rel string
		file
	}
	var jobs []job
	err := walk(ctx, l.dir, func(rel string, d fs.DirEntry) error {
		i, err := os.Stat(filepath.Join(l.dir, rel)) // d may be a link
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			unread = append(unread, rel)
		}
		if err != nil || !i.Mode().IsRegular() {
			return nil
		}
		seen[rel] = true
		f := file{Size: i.Size(), Mod: i.ModTime().UnixNano()}
		if old, ok := l.files[rel]; !ok || old.Size != f.Size || old.Mod != f.Mod {
			jobs = append(jobs, job{rel, f})
		}
		return nil
	}, func(rel string) { unread = append(unread, rel) })
	if err != nil {
		return err
	}
	if len(seen) == 0 && len(l.files) > 0 {
		return errEmpty // what is known of it stays for when it is back
	}
	below := func(rel string) bool {
		return slices.ContainsFunc(unread, func(d string) bool {
			return rel == d || strings.HasPrefix(rel, d+string(filepath.Separator))
		})
	}
	changed := len(jobs) > 0
	for rel := range l.files {
		if !seen[rel] && !below(rel) {
			delete(l.files, rel)
			changed = true
		}
	}
	if !changed {
		return nil
	}

	todo, done := make(chan job), make(chan job)
	var readers sync.WaitGroup
	for range max(runtime.NumCPU()/2, 1) {
		readers.Go(func() {
			for j := range todo {
				j.read(filepath.Join(l.dir, j.rel))
				done <- j
			}
		})
	}
	go func() {
		defer close(done)
		defer readers.Wait()
		defer close(todo)
		for _, j := range jobs {
			select {
			case todo <- j:
			case <-ctx.Done():
				return
			}
		}
	}()
	shown := time.Now()
	for j := range done {
		l.files[j.rel] = j.file
		if time.Since(shown) > showEvery {
			show(l.group())
			shown = time.Now()
		}
	}
	// Even when stopped, what was read needn't be read again.
	// If it can't be saved, the next start is only slower.
	_ = l.save()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	show(l.group())
	return nil
}

func (l *Library) load() map[string]file {
	var i indexFile
	b, err := os.ReadFile(l.index)
	if err != nil || json.Unmarshal(b, &i) != nil || i.Version != indexVersion || i.Dir != l.dir || i.Files == nil {
		return map[string]file{} // read the files again
	}
	return i.Files
}

func (l *Library) save() error {
	b, err := json.Marshal(indexFile{indexVersion, l.dir, l.files})
	if err != nil {
		return err
	}
	dir := filepath.Dir(l.index)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".folder-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	_, err = tmp.Write(b)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), l.index)
}

// Forget removes what was kept about the folder. The music stays.
func (l *Library) Forget() { _ = os.Remove(l.index) }

// read fills in what the file at path says about itself. A file that can't be
// read keeps its place, under the names of its folder and itself.
func (f *file) read(path string) {
	if p, err := taglib.ReadProperties(path); err == nil {
		f.Length = p.Length
		f.Lossless = p.Format == "flac" || p.Format == "wav" || p.InnerCodec == "alac" || p.InnerCodec == "flac" || p.InnerCodec == "pcm"
	}
	tags, err := taglib.ReadTags(path)
	if err != nil {
		return
	}
	get := func(names ...string) string {
		for _, n := range names {
			if v := tags[n]; len(v) > 0 && strings.TrimSpace(v[0]) != "" {
				return strings.TrimSpace(music.Printable(v[0]))
			}
		}
		return ""
	}
	f.Title, f.Artist, f.Album = get(taglib.Title), get(taglib.Artist), get(taglib.Album)
	f.AlbumArtist, f.Release = get(taglib.AlbumArtist, "ALBUM ARTIST"), get(taglib.MusicBrainzAlbumID)
	f.Compilation = get(taglib.Compilation) == "1"
	f.Disc, f.Number = number(get(taglib.DiscNumber)), number(get(taglib.TrackNumber))
	f.DiscTitle = get(taglib.DiscSubtitle, "SETSUBTITLE")
	for _, g := range tags[taglib.Genre] {
		if g = strings.TrimSpace(music.Printable(g)); g != "" {
			f.Genres = append(f.Genres, g)
		}
	}
	if y := get("ORIGINALDATE", "ORIGINALYEAR", taglib.Date, "YEAR"); len(y) >= 4 {
		f.Year = number(y[:4])
	}
}

// number reads "3" and "3/12".
func number(s string) int {
	s, _, _ = strings.Cut(s, "/")
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// entry is a file on its way into an album.
type entry struct {
	rel, dir string
	file
}

// group sorts the files into albums, and keeps their tracks.
func (l *Library) group() []music.Album {
	groups := map[string][]entry{}
	for rel, f := range l.files {
		e := entry{rel, filepath.Dir(rel), f}
		k := "tags\x00" + music.Fold(f.AlbumArtist) + "\x00" + music.Fold(f.Album) + "\x00" + f.Release
		if f.Album == "" || f.AlbumArtist == "" {
			// Not enough to tell albums in different folders apart.
			k = "folder\x00" + e.dir + "\x00" + music.Fold(f.Album)
		}
		groups[k] = append(groups[k], e)
	}
	tracks := map[string][]music.Track{}
	var albums []music.Album
	for k, es := range groups {
		for sub, es := range apart(es) {
			sum := sha256.Sum256([]byte(k + "\x00" + sub))
			id := hex.EncodeToString(sum[:12])
			a, ts := l.album(id, es)
			albums, tracks[id] = append(albums, a), ts
		}
	}
	slices.SortFunc(albums, func(a, b music.Album) int { return cmp.Compare(a.ID, b.ID) })
	l.mu.Lock()
	l.tracks = tracks
	l.mu.Unlock()
	return albums
}

// apart splits files with the same tags by folder if a track is there twice:
// then they are two copies, such as FLAC and MP3, not two discs.
func apart(es []entry) map[string][]entry {
	type place struct{ disc, number int }
	dirs := map[place]string{}
	for _, e := range es {
		p := place{e.Disc, e.Number}
		if d, ok := dirs[p]; ok && d != e.dir {
			byDir := map[string][]entry{}
			for _, e := range es {
				byDir[e.dir] = append(byDir[e.dir], e)
			}
			return byDir
		}
		dirs[p] = e.dir
	}
	return map[string][]entry{"": es}
}

func (l *Library) album(id string, es []entry) (music.Album, []music.Track) {
	slices.SortFunc(es, func(a, b entry) int {
		return cmp.Or(cmp.Compare(max(a.Disc, 1), max(b.Disc, 1)), cmp.Compare(a.Number, b.Number), cmp.Compare(a.rel, b.rel))
	})
	f := es[0]
	al := music.Album{ID: id, Title: f.Album, Artist: f.AlbumArtist, Tracks: len(es)}
	if al.Title == "" {
		folder := f.dir
		if folder == "." {
			folder = l.dir
		}
		al.Title = music.Printable(filepath.Base(folder))
	}
	if al.Artist == "" {
		al.Artist = f.Artist
		for _, e := range es {
			if e.Compilation || e.Artist != f.Artist {
				al.Artist = various
			}
		}
	}
	if al.Artist == "" {
		al.Artist = unknownArtist
	}
	ts := make([]music.Track, len(es))
	for i, e := range es {
		ext := filepath.Ext(e.rel)
		t := music.Track{ID: e.rel, Title: e.Title, Artist: e.Artist, Album: al.Title, AlbumID: id, Disc: e.Disc, DiscTitle: e.DiscTitle, Number: e.Number, Length: e.Length,
			Library: l.name, Format: strings.ToUpper(ext[1:]), Lossless: e.Lossless}
		if t.Title == "" {
			t.Title = music.Printable(strings.TrimSuffix(filepath.Base(e.rel), ext))
		}
		if t.Artist == "" {
			t.Artist = al.Artist
		}
		ts[i] = t
		al.Length += e.Length
		if m := time.Unix(0, e.Mod); m.After(al.Added) {
			al.Added = m
		}
		for _, g := range e.Genres {
			if !slices.Contains(al.Genres, g) {
				al.Genres = append(al.Genres, g)
			}
		}
		if al.Year == 0 {
			al.Year = e.Year
		}
	}
	return al, ts
}
