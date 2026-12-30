package player

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

func needMPV(t testing.TB) {
	if inPage(t) != nil {
		return
	}
	if _, err := exec.LookPath("mpv"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("mpv is not installed")
		}
		t.Skip("mpv is not installed")
	}
}

// silent returns a player without sound, whose tracks are silent files in a
// folder: the source of track "x" is "x.wav".
func silent(t *testing.T) (*Player, string) {
	t.Helper()
	needMPV(t)
	dir := t.TempDir()
	p := New(Options{Deck: inPage(t), Args: []string{"--ao=null"}, Source: func(t music.Track) (string, error) {
		if t.ID == "nosource" {
			return "", errors.New("no such track")
		}
		return filepath.Join(dir, t.ID+".wav"), nil
	}}, Saved{Volume: 100})
	t.Cleanup(p.Close)
	return p, dir
}

// files makes silent files and returns their tracks.
func files(t *testing.T, dir string, length time.Duration, ids ...string) []music.Track {
	t.Helper()
	var ts []music.Track
	for _, id := range ids {
		if err := os.WriteFile(filepath.Join(dir, id+".wav"), subsonictest.Silence(length), 0o600); err != nil {
			t.Fatal(err)
		}
		ts = append(ts, music.Track{ID: id, Title: "Track " + id, Length: length})
	}
	return ts
}

func wait(t *testing.T, p *Player, what string, ok func(State) bool) State {
	t.Helper()
	end := time.Now().Add(8 * time.Second)
	for {
		s := p.State()
		if ok(s) {
			return s
		}
		if time.Now().After(end) {
			t.Fatalf("no %s; state %+v", what, s)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func on(id string) func(State) bool {
	return func(s State) bool { return s.Playing && !s.Loading && s.Track.ID == id }
}

func TestPlaysThroughAndStops(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, 700*time.Millisecond, "a", "b", "c")
	begin := time.Now()
	if err := p.Play(ts, 0); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"a", "b", "c"} {
		if s := wait(t, p, "track "+id, on(id)); s.Index != i || s.Count != 3 {
			t.Errorf("%s is %d of %d", id, s.Index, s.Count)
		}
	}
	wait(t, p, "end", func(s State) bool { return !s.Playing })
	if d := time.Since(begin); d < 2050*time.Millisecond {
		t.Errorf("three tracks of 0.7s took only %s", d)
	}
	if s := p.State(); s.Notice != "" {
		t.Errorf("notice %q", s.Notice)
	}
	// And again, with the same mpv.
	if err := p.Play(ts, 2); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "c again", on("c"))
}

func TestControls(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b", "c")
	p.Next() // nothing plays yet
	p.TogglePause()
	if err := p.Play(ts, 1); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "b", on("b"))
	wait(t, p, "progress", func(s State) bool { return s.Position > 200*time.Millisecond })
	p.TogglePause()
	time.Sleep(100 * time.Millisecond)
	at := p.State().Position
	time.Sleep(250 * time.Millisecond)
	if s := p.State(); !s.Paused || s.Position-at > 60*time.Millisecond {
		t.Errorf("paused at %s, now %+v", at, s)
	}
	p.TogglePause()
	wait(t, p, "more progress", func(s State) bool { return !s.Paused && s.Position > at+100*time.Millisecond })
	p.Previous()
	wait(t, p, "a", on("a"))
	p.Previous() // the first track starts again
	wait(t, p, "a again", on("a"))
	p.Next()
	p.Next()
	p.Previous()
	p.Next()
	wait(t, p, "c after quick presses", on("c"))
	p.Next()
	wait(t, p, "end after the last", func(s State) bool { return !s.Playing })
}

func TestPausedNextPlays(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	if err := p.Play(files(t, dir, time.Minute, "a", "b"), 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	p.TogglePause()
	p.Next()
	wait(t, p, "b playing", func(s State) bool { return on("b")(s) && !s.Paused && s.Position > 50*time.Millisecond })
}

func TestMissingFilesAreSkipped(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	good := files(t, dir, 700*time.Millisecond, "a", "b", "c")
	bad := music.Track{ID: "gone", Title: "Gone"}
	if err := p.Play([]music.Track{good[0], bad, good[1], {ID: "nosource", Title: "No source"}, good[2]}, 0); err != nil {
		t.Fatal(err)
	}
	s := wait(t, p, "notice", func(s State) bool { return strings.Contains(s.Notice, `Can't play "Gone"`) })
	if strings.Contains(s.Notice, dir) {
		t.Errorf("the notice shows the path: %q", s.Notice)
	}
	wait(t, p, "b", on("b"))
	wait(t, p, "notice", func(s State) bool { return strings.Contains(s.Notice, `Can't play "No source"`) })
	wait(t, p, "c", on("c"))
}

func TestStopsAfterThreeFailures(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	good := files(t, dir, time.Minute, "a")
	var q []music.Track
	for i := range 3 {
		q = append(q, music.Track{ID: fmt.Sprint("gone", i), Title: fmt.Sprint("Gone ", i)})
	}
	if err := p.Play(append(q, good...), 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "stop", func(s State) bool { return !s.Playing && strings.Contains(s.Notice, `the last one "Gone 2"`) })
	time.Sleep(150 * time.Millisecond)
	if s := p.State(); s.Playing {
		t.Errorf("went on with %+v", s.Track)
	}
}

// The next track is fetched while the first still plays, and starts right
// after it.
func TestGapless(t *testing.T) {
	t.Parallel()
	needMPV(t)
	var mu sync.Mutex
	fetched := map[string]time.Time{}
	body := subsonictest.Silence(time.Second)
	web := http.NewServeMux()
	web.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if _, ok := fetched[r.URL.Path]; !ok {
			fetched[r.URL.Path] = time.Now()
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(body)
	})
	s := serve(t, web)
	p := New(Options{Deck: inPage(t), Args: []string{"--ao=null"}, Source: func(t music.Track) (string, error) { return s + "/" + t.ID, nil }}, Saved{Volume: 100})
	t.Cleanup(p.Close)
	if err := p.Play([]music.Track{{ID: "a"}, {ID: "b"}}, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	a := time.Now()
	wait(t, p, "b", func(s State) bool { return s.Track.ID == "b" })
	if d := time.Since(a); d > 1300*time.Millisecond {
		t.Errorf("b came %s after a began", d)
	}
	mu.Lock()
	defer mu.Unlock()
	if d := fetched["/b"].Sub(a); d > 600*time.Millisecond {
		t.Errorf("b was fetched only %s after a began", d)
	}
}

func TestArgumentsAreNotSecret(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	if err := p.Play(files(t, dir, time.Minute, "secret-token"), 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "track", on("secret-token"))
	p.mu.Lock()
	args := strings.Join(p.mpv.(*process).cmd.Args, " ")
	p.mu.Unlock()
	if strings.Contains(args, "secret") || strings.Contains(args, dir) {
		t.Errorf("arguments: %s", args)
	}
}

func TestWithoutMPV(t *testing.T) {
	src := func(music.Track) (string, error) { return "x", nil }
	p := New(Options{Command: "no-such-mpv", Source: src}, Saved{Volume: 100})
	if err := p.Play([]music.Track{{ID: "a"}}, 0); !errors.Is(err, ErrNoMPV) {
		t.Errorf("got %v", err)
	}
	// Something that ends at once, as an mpv that doesn't know an option.
	p = New(Options{Command: "false", Source: src}, Saved{Volume: 100})
	if err := p.Play([]music.Track{{ID: "a"}}, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "notice", func(s State) bool { return !s.Playing && strings.Contains(s.Notice, "could not start") })
}

func TestMPVDies(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a")
	if err := p.Play(ts, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	p.mu.Lock()
	_ = p.mpv.(*process).cmd.Process.Kill()
	p.mu.Unlock()
	wait(t, p, "notice", func(s State) bool { return !s.Playing && strings.Contains(s.Notice, "unexpectedly") })
	if err := p.Play(ts, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a after a restart", on("a"))
}

func TestCloseEndsMPV(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	if err := p.Play(files(t, dir, time.Minute, "a"), 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	m := p.mpv.(*process)
	p.Close()
	select {
	case <-m.done:
	default:
		t.Error("mpv still runs")
	}
}

// TestKilled runs this test binary as another process that plays, kills it,
// and looks whether its mpv is gone.
func TestKilled(t *testing.T) {
	t.Parallel()
	if dir := os.Getenv("IDELIA_TEST_PLAY"); dir != "" {
		p := New(Options{Args: []string{"--ao=null"}, Source: func(music.Track) (string, error) { return dir + "/a.wav", nil }}, Saved{Volume: 100})
		_ = p.Play([]music.Track{{ID: "a"}}, 0)
		wait(t, p, "a", on("a"))
		fmt.Println("PID", p.mpv.(*process).cmd.Process.Pid)
		time.Sleep(time.Minute)
	}
	needMPV(t)
	dir := t.TempDir()
	files(t, dir, time.Minute, "a")
	cmd := exec.Command(os.Args[0], "-test.run=^TestKilled$")
	cmd.Env = append(os.Environ(), "IDELIA_TEST_PLAY="+dir)
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var pid int
	if _, err := fmt.Fscanf(out, "PID %d\n", &pid); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	for range 200 {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Error("mpv went on after the player was killed")
}

func ids(p *Player) string {
	var out []string
	for _, t := range p.Queue() {
		out = append(out, t.ID)
	}
	return strings.Join(out, " ")
}

func TestEditingWhilePlaying(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, 1500*time.Millisecond, "a", "b", "c", "d")
	if err := p.Play(ts[:2], 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	time.Sleep(200 * time.Millisecond) // mpv has loaded b
	p.Add(ts[2:3], true)
	p.Add(ts[3:], false)
	if got := ids(p); got != "a c d b" {
		t.Fatalf("queue %s", got)
	}
	wait(t, p, "c after a", func(s State) bool { return s.Track.ID != "a" })
	if s := p.State(); s.Track.ID != "c" || s.Index != 1 {
		t.Fatalf("got %+v", s)
	}
	if to := p.Move(2, 1); to != 3 || ids(p) != "a c b d" {
		t.Fatalf("moved to %d: %s", to, ids(p))
	}
	if to := p.Move(3, -1); to != 2 || ids(p) != "a c d b" {
		t.Fatalf("moved to %d: %s", to, ids(p))
	}
	p.Remove(0) // before the current one
	if s := p.State(); s.Index != 0 || s.Track.ID != "c" {
		t.Errorf("after removing an earlier one: %+v", s)
	}
	wait(t, p, "d after c", func(s State) bool { return s.Track.ID != "c" })
	if s := p.State(); s.Track.ID != "d" {
		t.Fatalf("got %+v", s)
	}
	p.Remove(1) // the current one
	wait(t, p, "b after removing d", on("b"))
	p.Clear()
	if s := p.State(); s.Playing || s.Count != 0 {
		t.Errorf("after clearing: %+v", s)
	}
}

// Many edits while mpv goes from one track to the next must not confuse the
// two.
func TestEditingAtTheEndOfTracks(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, 150*time.Millisecond, "a", "b", "c", "d", "e", "f", "g", "h")
	long := files(t, dir, time.Minute, "z")
	if err := p.Play(append(ts, long...), 0); err != nil {
		t.Fatal(err)
	}
	for i := range 120 {
		s := p.State()
		if s.Track.ID == "z" {
			break
		}
		// The next track may start before Move, so stay clear of z: it has to
		// remain the last.
		if s.Index+3 < s.Count-1 {
			p.Move(s.Index+1+i%2, 1)
		}
		time.Sleep(11 * time.Millisecond)
	}
	s := wait(t, p, "z at the end", on("z"))
	if s.Notice != "" || p.Queue()[s.Index].ID != "z" {
		t.Errorf("%+v; queue %s", s, ids(p))
	}
	p.mu.Lock()
	p.mpv.send(func(r message) {
		if r.Data.Text != p.o.source("z") {
			t.Errorf("mpv plays %q", r.Data.Text)
		}
		p.say("checked")
	}, "get_property", "path")
	p.mu.Unlock()
	wait(t, p, "answer", func(s State) bool { return s.Notice == "checked" })
}

func (o Options) source(id string) string { s, _ := o.Source(music.Track{ID: id}); return s }

func TestQueueWhenStopped(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b", "c")
	p.Add(ts[:2], false)
	time.Sleep(50 * time.Millisecond)
	if s := p.State(); s.Playing || s.Count != 2 {
		t.Fatalf("adding started the music: %+v", s)
	}
	p.Add(ts[2:], true)
	if ids(p) != "c a b" {
		t.Errorf("queue %s", ids(p))
	}
	if err := p.TogglePause(); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "c", on("c"))
	p.Next()
	wait(t, p, "a", on("a"))
	p.ChangeVolume(-30)
	kept := p.Saved()

	// Another start goes on with a, but not by itself.
	q := New(p.o, kept)
	t.Cleanup(q.Close)
	time.Sleep(50 * time.Millisecond)
	if s := q.State(); s.Playing || s.Index != 1 || s.Count != 3 || s.Volume != 70 {
		t.Fatalf("restored %+v", s)
	}
	if err := q.TogglePause(); err != nil {
		t.Fatal(err)
	}
	wait(t, q, "a", on("a"))
	if err := q.Jump(2); err != nil {
		t.Fatal(err)
	}
	wait(t, q, "b", on("b"))
}

func TestSeekAndReports(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	var mu sync.Mutex
	var got []string
	p.o.Report = func(t music.Track, played bool, _ time.Time) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, fmt.Sprint(t.ID, played))
		return nil
	}
	ts := append(files(t, dir, time.Minute, "long"), files(t, dir, 3*time.Second, "short")...)
	if err := p.Play(ts, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "long", on("long"))
	p.Seek(30 * time.Second)
	wait(t, p, "seek", func(s State) bool { return s.Position > 29*time.Second })
	p.Seek(-10 * time.Second)
	wait(t, p, "seek back", func(s State) bool { return s.Position < 25*time.Second })
	p.Seek(39 * time.Second) // most of it is behind, and nearly nothing heard
	wait(t, p, "short", on("short"))
	wait(t, p, "end", func(s State) bool { return !s.Playing })
	p.Close()
	mu.Lock()
	defer mu.Unlock()
	if want := "[longfalse shortfalse shorttrue]"; fmt.Sprint(got) != want {
		t.Errorf("reports %v, want %s", got, want)
	}
}

// up returns the queue with [ ] around what was added by hand and is still to
// come.
func up(p *Player) string {
	s, out := p.State(), []string{}
	for i, t := range p.Queue() {
		x := t.ID
		if i == s.NextFrom && i < s.NextTo {
			x = "[" + x
		}
		if i == s.NextTo-1 && i >= s.NextFrom {
			x += "]"
		}
		out = append(out, x)
	}
	return strings.Join(out, " ")
}

func TestWhatIsAddedByHandStays(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b", "c", "x", "y", "d", "e")
	is := func(want string) {
		t.Helper()
		if got := up(p); got != want {
			t.Fatalf("queue %q, want %q", got, want)
		}
	}
	play := func(from, to, start int) {
		t.Helper()
		if err := p.Play(ts[from:to], start); err != nil {
			t.Fatal(err)
		}
	}
	play(0, 3, 0)
	p.Add(ts[3:4], false)
	p.Add(ts[4:5], false)
	is("a [x y] b c")
	play(5, 7, 0) // another album
	is("d [x y] e")
	p.Next()
	wait(t, p, "x", on("x"))
	is("d x [y] e")
	p.Previous()
	is("d [x y] e")
	p.Next()
	play(0, 3, 1) // x was playing, so only y is left
	is("a b [y] c")
	if err := p.Jump(3); err != nil {
		t.Fatal(err)
	}
	is("a b c [y]")
	if err := p.Jump(0); err != nil {
		t.Fatal(err)
	}
	is("a [y] b c")

	// Moving between the parts.
	p.Move(1, 1)
	is("a b y c")
	p.Add(ts[3:4], true)
	is("a [x] b y c")
	p.Move(2, -1)
	is("a [b x] y c")

	// A new start keeps it, and so does playing something else then.
	q := New(p.o, p.Saved())
	t.Cleanup(q.Close)
	if got := up(q); got != "a [b x] y c" {
		t.Errorf("restored %q", got)
	}
	if err := q.Play(ts[5:7], 0); err != nil || up(q) != "d [b x] e" {
		t.Errorf("after a new start %q %v", up(q), err)
	}

	// Once everything has played there is nothing to keep.
	for range 5 {
		p.Next()
	}
	if s := p.State(); s.Playing {
		t.Fatalf("still plays %+v", s)
	}
	is("a b x y c")
	p.Add(ts[5:6], false) // comes first, not after the old album
	is("[d] a b x y c")
}

func TestLibraryGoneStopsAndGoesOnThere(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b")
	var mu sync.Mutex
	var gone error
	set := func(err error) { mu.Lock(); gone = err; mu.Unlock() }
	src := p.o.Source
	p.o.Source = func(t music.Track) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if gone != nil {
			return "", gone
		}
		return src(t)
	}
	for _, c := range []struct {
		err  error
		says string
	}{{music.Unreachable("no answer"), "can't be reached (no answer)"}, {music.Refused("wrong password"), "wrong password; add"}} {
		set(nil)
		if err := p.Play(ts, 0); err != nil {
			t.Fatal(err)
		}
		wait(t, p, "a", on("a"))
		set(c.err)
		p.Next()
		s := wait(t, p, "stop", func(s State) bool { return !s.Playing && strings.Contains(s.Notice, c.says) })
		if s.Index != 1 {
			t.Errorf("lost the place: %+v", s)
		}
		set(nil)
		if err := p.TogglePause(); err != nil {
			t.Fatal(err)
		}
		wait(t, p, "b", on("b"))
	}
}

func TestNothingPlayable(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	bad := music.Track{ID: "nosource", Title: "Bad"}
	good := files(t, dir, 300*time.Millisecond, "a")
	if err := p.Play([]music.Track{good[0], bad, bad}, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	wait(t, p, "end", func(s State) bool { return !s.Playing && strings.Contains(s.Notice, "Bad") })
}

// A folder on the network can hang for minutes.
func TestHangingFolder(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b")
	free := make(chan struct{})
	defer close(free)
	src := p.o.Source
	p.o.Source = func(t music.Track) (string, error) {
		if t.ID == "b" {
			<-free
		}
		return src(t)
	}
	begin := time.Now()
	if err := p.Play(ts, 0); err != nil { // b is looked up in advance
		t.Fatal(err)
	}
	wait(t, p, "a", on("a"))
	p.Next()
	if s := p.State(); !s.Loading || s.Track.ID != "b" {
		t.Errorf("%+v", s)
	}
	p.Previous()
	wait(t, p, "a again", on("a"))
	if d := time.Since(begin); d > 5*time.Second {
		t.Errorf("took %s", d)
	}
}

func TestNoSoundOutput(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	p.o.Args = []string{"--ao=pcm", "--ao-pcm-file=" + dir + "/none/x.wav"}
	p.o.Report = func(music.Track, bool, time.Time) error { t.Error("reported as playing"); return nil }
	if err := p.Play(files(t, dir, time.Minute, "a", "b"), 0); err != nil {
		t.Fatal(err)
	}
	s := wait(t, p, "stop", func(s State) bool { return !s.Playing && s.Notice != "" })
	if s.Index != 0 || !strings.Contains(s.Notice, "sound output failed") {
		t.Errorf("%+v", s)
	}
}

// A file that ends early although its server works is played as far as it
// goes, once.
func TestShortFile(t *testing.T) {
	t.Parallel()
	needMPV(t)
	body := subsonictest.Silence(30 * time.Second)
	web := http.NewServeMux()
	web.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		if r.URL.Path == "/short" {
			_, _ = w.Write(body[:len(body)/20])
			return
		}
		_, _ = w.Write(body)
	})
	s := serve(t, web)
	p := New(Options{Deck: inPage(t), Args: []string{"--ao=null"}, Source: func(t music.Track) (string, error) { return s + "/" + t.ID, nil }}, Saved{Volume: 100})
	t.Cleanup(p.Close)
	if err := p.Play([]music.Track{{ID: "short", Length: 30 * time.Second}, {ID: "b"}}, 0); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "b", on("b"))
}

func TestRepeat(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	var mu sync.Mutex
	played := 0
	p.o.Report = func(_ music.Track, yes bool, _ time.Time) error {
		mu.Lock()
		defer mu.Unlock()
		if yes {
			played++
		}
		return nil
	}
	ts := files(t, dir, 2*time.Second, "a", "b")
	if r := p.ChangeRepeat(); r != RepeatAll {
		t.Fatal(r)
	}
	if err := p.Play(ts[:1], 0); err != nil {
		t.Fatal(err)
	}
	p.Add(ts[1:], false)
	wait(t, p, "b", on("b"))
	wait(t, p, "a again", on("a"))
	if got := up(p); got != "a b" {
		t.Errorf("queue %s", got)
	}
	if r := p.ChangeRepeat(); r != RepeatOne {
		t.Fatal(r)
	}
	mu.Lock()
	before := played
	mu.Unlock()
	time.Sleep(4500 * time.Millisecond)
	mu.Lock()
	if n := played - before; n < 2 || n > 3 {
		t.Errorf("a counted %d times in 4.5 seconds", n)
	}
	mu.Unlock()
	if s := p.State(); s.Track.ID != "a" || !s.Playing {
		t.Errorf("%+v", s)
	}
	p.Next() // goes on all the same
	wait(t, p, "b", on("b"))
	p.ChangeRepeat()
	wait(t, p, "end", func(s State) bool { return !s.Playing && s.Over })
}

func TestShuffleKeepsUpNext(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	var ids []string
	for i := range 30 {
		ids = append(ids, fmt.Sprintf("t%02d", i))
	}
	ts := files(t, dir, time.Minute, ids...)
	if err := p.Play(ts[:28], 2); err != nil {
		t.Fatal(err)
	}
	p.Add(ts[28:], false)
	before := up(p)
	p.Shuffle()
	after := up(p)
	const kept = "t00 t01 t02 [t28 t29] "
	if !strings.HasPrefix(after, kept) || after == before || len(after) != len(before) {
		t.Errorf("before %s\nafter  %s", before, after)
	}
}

func TestGoesOnWhereItWas(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	ts := files(t, dir, time.Minute, "a", "b")
	if err := p.Play(ts, 1); err != nil {
		t.Fatal(err)
	}
	wait(t, p, "b", on("b"))
	p.Seek(20 * time.Second)
	wait(t, p, "seek", func(s State) bool { return s.Position > 19*time.Second })
	p.Close()
	q := New(p.o, p.Saved())
	t.Cleanup(q.Close)
	if s := q.State(); s.Playing || s.Over || s.Index != 1 || s.Position < 19*time.Second {
		t.Fatalf("%+v", s)
	}
	if err := q.TogglePause(); err != nil {
		t.Fatal(err)
	}
	s := wait(t, q, "b", on("b"))
	wait(t, q, "progress", func(now State) bool { return now.Position > s.Position })
	if s.Position < 19*time.Second || s.Position > 25*time.Second {
		t.Errorf("went on at %s", s.Position)
	}
}

func TestJumpWhileLoading(t *testing.T) {
	t.Parallel()
	p, dir := silent(t)
	if err := p.Play(files(t, dir, time.Minute, "a", "b"), 0); err != nil {
		t.Fatal(err)
	}
	p.SeekTo(20 * time.Second)
	p.Seek(10 * time.Second)
	wait(t, p, "the place", func(s State) bool { return !s.Loading && s.Position > 29*time.Second && s.Position < 40*time.Second })
	p.Next()
	wait(t, p, "b from its start", func(s State) bool { return on("b")(s) && !s.Loading && s.Position < 5*time.Second })
}
