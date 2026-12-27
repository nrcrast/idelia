//go:build unix

package player

import (
	"bufio"
	"encoding/json"
	"fmt"
	"iter"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// process is a running mpv and the connection to it.
type process struct {
	cmd  *exec.Cmd
	conn net.Conn
	done chan struct{} // closed when mpv has ended

	mu      sync.Mutex
	id      int
	replies map[int]func(message)

	closing sync.Once
}

// message is anything mpv says: an event, or the reply to a command.
type message struct {
	Event     string  `json:"event"`
	Entry     int64   `json:"playlist_entry_id"`
	Reason    string  `json:"reason"`
	FileError string  `json:"file_error"`
	Name      string  `json:"name"`
	Data      payload `json:"data"`
	RequestID int     `json:"request_id"`
}

// payload is a value of the kinds idelia uses; other kinds leave it empty.
type payload struct {
	Bool   *bool
	Number *float64
	Text   string
	Entry  int64 // the playlist entry a loadfile made
}

func (d *payload) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case bool:
		d.Bool = &v
	case float64:
		d.Number = &v
	case string:
		d.Text = v
	case map[string]any:
		if n, ok := v["playlist_entry_id"].(float64); ok {
			d.Entry = int64(n)
		}
	}
	return nil
}

// startMPV starts mpv with one end of a private connection. Its arguments
// hold nothing about the music: addresses go over the connection, since any
// user can see arguments.
func startMPV(command string, extra []string) (*process, error) {
	path, err := exec.LookPath(command)
	if err != nil {
		return nil, exec.ErrNotFound
	}
	syscall.ForkLock.RLock()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err == nil {
		syscall.CloseOnExec(fds[0])
		syscall.CloseOnExec(fds[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	ours, theirs := os.NewFile(uintptr(fds[0]), "mpv"), os.NewFile(uintptr(fds[1]), "idelia")
	defer theirs.Close()
	conn, err := net.FileConn(ours)
	ours.Close()
	if err != nil {
		return nil, err
	}
	args := append([]string{
		"--no-config", "--load-scripts=no", "--ytdl=no", "--no-terminal",
		"--idle=yes", "--no-video", "--audio-display=no",
		"--gapless-audio=weak", "--prefetch-playlist=yes",
		"--network-timeout=15", // a silent server; the default is 60 seconds
		"--audio-client-name=idelia",
		"--input-ipc-client=fd://3", // the first of ExtraFiles
	}, extra...)
	cmd := exec.Command(path, args...)
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.Env = soundEnv(os.Environ(), fmt.Sprintf("/run/user/%d", os.Getuid()))
	// Ctrl-C in the terminal is for idelia, not for mpv.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		conn.Close()
		return nil, err
	}
	m := &process{cmd: cmd, conn: conn, done: make(chan struct{}), replies: map[int]func(message){}}
	go func() { _ = cmd.Wait(); close(m.done) }()
	return m, nil
}

// soundEnv returns env with XDG_RUNTIME_DIR set to dir if it is missing and
// dir is the user's own. Some terminals don't set it, and without it mpv can't
// find PulseAudio or PipeWire: it then writes to the sound card directly,
// which is only static in some virtual machines.
func soundEnv(env []string, dir string) []string {
	const name = "XDG_RUNTIME_DIR="
	for _, v := range env {
		if strings.HasPrefix(v, name) && v != name {
			return env
		}
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return env
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return env
	}
	return append(slices.Clone(env), name+dir)
}

// send gives mpv a command: its name and arguments, or one map with names for
// them. reply, if not nil, is what to do with its
// answer.
func (m *process) send(reply func(message), command ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.id++
	if reply != nil {
		m.replies[m.id] = reply
	}
	what := any(command)
	if named, ok := command[0].(map[string]any); ok {
		what = named
	}
	b, err := json.Marshal(map[string]any{"command": what, "request_id": m.id})
	if err != nil {
		panic(fmt.Sprintf("player: command %v: %v", command[0], err)) // only strings, numbers and booleans
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := m.conn.Write(append(b, '\n')); err != nil {
		m.conn.Close() // mpv is gone or stuck; listen sees it
	}
}

// reply returns what to do with the answer msg, or nil.
func (m *process) reply(msg message) func(message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.replies[msg.RequestID]
	delete(m.replies, msg.RequestID)
	return f
}

// messages yields what mpv says until the connection ends.
func (m *process) messages() iter.Seq[message] {
	return func(yield func(message) bool) {
		s := bufio.NewScanner(m.conn)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			var msg message
			if json.Unmarshal(s.Bytes(), &msg) == nil && !yield(msg) {
				return
			}
		}
	}
}

// close ends mpv: closing the connection is enough, unless it is stuck.
func (m *process) close() {
	m.closing.Do(func() {
		m.conn.Close()
		select {
		case <-m.done:
		case <-time.After(2 * time.Second):
			_ = m.cmd.Process.Kill()
			<-m.done
		}
	})
}
