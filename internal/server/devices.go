package server

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/file"
	"github.com/nrcrast/idelia/internal/server/api"
)

const (
	codeLife    = 10 * time.Minute
	codeTries   = 5
	mostDevices = 100
	// alphabet has no characters that look alike.
	alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

var (
	errCode   = errors.New("this code isn't valid; get a new one")
	errUnpair = errors.New("this device has no access")
)

// device is one that has access. Its key is kept as it is: signing in the way
// Subsonic does needs it.
type device struct {
	ID, Name, Key string
	User          string // whose it is; there is only one so far
	Fetcher       bool   `json:"-"` // a program that only learns what is wanted
	Since, Seen   time.Time
}

// devices are those with access, and the code for the next one.
type devices struct {
	dir string
	now func() time.Time

	mu   sync.Mutex
	kept struct {
		Server  string // this server's ID
		Devices []device
		// Fetchers are apart in the file, as a server from before there were
		// any would take them for devices.
		Fetchers []device `json:",omitempty"`
	}
	tried string // the hash of the code that wrong ones were tried for
	wrong int
}

// pending is the file with a code. "idelia pair" writes it as well.
type pending struct {
	Hash    string
	Until   time.Time
	Fetcher bool `json:",omitempty"`
}

func loadDevices(dir string, now func() time.Time) (*devices, error) {
	d := &devices{dir: dir, now: now}
	b, err := os.ReadFile(d.path())
	if errors.Is(err, fs.ErrNotExist) {
		d.kept.Server = rand.Text()
		return d, d.keep()
	}
	if err == nil {
		err = json.Unmarshal(b, &d.kept)
	}
	if err == nil && d.kept.Server == "" {
		err = errors.New("it is incomplete")
	}
	if err != nil {
		return nil, fmt.Errorf("%s can't be read: %w", d.path(), err)
	}
	for _, x := range d.kept.Fetchers {
		x.Fetcher = true
		d.kept.Devices = append(d.kept.Devices, x)
	}
	d.kept.Fetchers = nil
	return d, nil
}

func (d *devices) path() string { return filepath.Join(d.dir, "devices.json") }

func (d *devices) keep() error {
	x := d.kept
	x.Devices, x.Fetchers = []device{}, nil
	for _, y := range d.kept.Devices {
		if y.Fetcher {
			x.Fetchers = append(x.Fetchers, y)
		} else {
			x.Devices = append(x.Devices, y)
		}
	}
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	return file.Write(d.path(), b)
}

func codePath(dir string) string { return filepath.Join(dir, "code.json") }

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// NewCode returns a code for one device, or for a program that fetches music,
// for the server whose data is in dir. The code before it is void.
func NewCode(dir string, now time.Time, fetcher bool) (api.Code, error) {
	if _, err := os.Stat(filepath.Join(dir, "devices.json")); err != nil {
		return api.Code{}, fmt.Errorf("no idelia server has its data in %s", dir)
	}
	var c []byte
	for b := make([]byte, 1); len(c) < 8; {
		_, _ = rand.Read(b)
		if n := int(b[0]); n < 256/len(alphabet)*len(alphabet) { // each equally likely
			c = append(c, alphabet[n%len(alphabet)])
		}
	}
	x := api.Code{Code: string(c[:4]) + "-" + string(c[4:]), Until: now.Add(codeLife), For: api.For{Fetcher: fetcher}}
	b, err := json.Marshal(pending{hash(string(c)), x.Until, fetcher})
	if err != nil {
		return x, err
	}
	return x, file.Write(codePath(dir), b)
}

// pair gives a device or fetcher a key if the code is right and for one.
func (d *devices) pair(code, name string, fetcher bool) (x device, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var p pending
	b, err := os.ReadFile(codePath(d.dir))
	if err != nil || json.Unmarshal(b, &p) != nil || p.Hash == "" || !d.now().Before(p.Until) {
		return x, errCode
	}
	if d.tried != p.Hash {
		d.tried, d.wrong = p.Hash, 0
	}
	code = strings.Map(func(r rune) rune {
		if strings.ContainsRune(alphabet, r) {
			return r
		}
		return -1
	}, strings.ToUpper(code))
	if d.wrong >= codeTries || subtle.ConstantTimeCompare([]byte(hash(code)), []byte(p.Hash)) != 1 {
		if d.wrong++; d.wrong >= codeTries {
			_ = os.Remove(codePath(d.dir))
		}
		return x, errCode
	}
	switch { // the code stays valid
	case p.Fetcher && !fetcher:
		return x, errors.New("this code is for a program that fetches music; idelia pair shows one for a device")
	case !p.Fetcher && fetcher:
		return x, errors.New("this code is for a device; idelia pair --fetcher shows one for a program")
	}
	if err := d.room(); err != nil {
		return x, err
	}
	if err := os.Remove(codePath(d.dir)); err != nil { // before the key exists, so that it can't work twice
		return x, err
	}
	return d.add(name, p.Fetcher)
}

// signIn gives a device a key after its user was recognized.
func (d *devices) signIn(name string) (device, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.room(); err != nil {
		return device{}, err
	}
	return d.add(name, false)
}

func (d *devices) room() error {
	if len(d.kept.Devices) >= mostDevices {
		return errors.New("there are too many devices; take one away first")
	}
	return nil
}

func (d *devices) add(name string, fetcher bool) (device, error) {
	x := device{ID: rand.Text()[:10], Name: name, Key: rand.Text(), User: "me", Fetcher: fetcher, Since: d.now(), Seen: d.now()}
	d.kept.Devices = append(d.kept.Devices, x)
	if err := d.keep(); err != nil {
		d.kept.Devices = d.kept.Devices[:len(d.kept.Devices)-1]
		return device{}, err
	}
	return x, nil
}

// who returns the device with a key.
func (d *devices) who(key string) (device, error) {
	return d.find(func(has string) bool { return subtle.ConstantTimeCompare([]byte(has), []byte(key)) == 1 })
}

// signed returns the device whose key makes a token with a salt, as the
// Subsonic API has it.
func (d *devices) signed(salt, token string) (device, error) {
	return d.find(func(has string) bool {
		sum := md5.Sum([]byte(has + salt))
		return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(token)) == 1
	})
}

func (d *devices) find(is func(key string) bool) (device, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	at := -1
	for i, x := range d.kept.Devices {
		if x.Key != "" && is(x.Key) {
			at = i
		}
	}
	if at < 0 {
		return device{}, errUnpair
	}
	x := &d.kept.Devices[at]
	if now := d.now(); now.Sub(x.Seen) > time.Hour {
		x.Seen = now
		_ = d.keep() // it is only for information
	}
	return *x, nil
}

func (d *devices) list(asks string) []api.Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []api.Device{}
	for _, x := range d.kept.Devices {
		out = append(out, api.Device{ID: x.ID, Name: x.Name, Since: x.Since, Seen: x.Seen, You: x.ID == asks, Fetcher: x.Fetcher})
	}
	return out
}

// has reports whether a device still has access.
func (d *devices) has(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.kept.Devices, func(x device) bool { return x.ID == id })
}

// fetch reports whether there is a program that fetches music.
func (d *devices) fetch() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(d.kept.Devices, func(x device) bool { return x.Fetcher })
}

// remove takes a device's access away, and returns its name.
func (d *devices) remove(id string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := slices.IndexFunc(d.kept.Devices, func(x device) bool { return x.ID == id })
	if i < 0 {
		return "", errors.New("there is no such device")
	}
	was := d.kept.Devices
	d.kept.Devices = slices.Delete(slices.Clone(was), i, i+1)
	if err := d.keep(); err != nil {
		d.kept.Devices = was
		return "", err
	}
	return was[i].Name, nil
}
