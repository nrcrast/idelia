// Package api is what idelia and its server say to each other, and the client.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/plex"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/suggest"
)

const (
	timeout    = time.Minute
	mostAnswer = 16 << 20
)

// ErrKey is the error for a device that has no access any more.
var ErrKey = errors.New("this device has no access any more; pair it again in the settings")

// Joining asks for access with a code.
type Joining struct {
	Code string `json:"code"`
	Name string `json:"name"` // of the device
	// May is what a plugin wants to do; a device leaves it out. The code must
	// be for a plugin, too, so that none gets a device's access by mistake.
	May []string `json:"may,omitempty"`
}

// MayWanted lets a plugin see what music is wanted, and report how far it is.
const MayWanted = "wanted"

// Login asks for access with the login of the user whose music the server
// plays. Each kind of music server has its own way to sign in.
type Login struct {
	Name     string         `json:"name"` // of the device
	Subsonic *SubsonicLogin `json:"subsonic,omitempty"`
}

// SubsonicLogin has a salt and the hash of the password with it.
type SubsonicLogin struct {
	User  string `json:"user"`
	Salt  string `json:"salt"`
	Token string `json:"token"`
}

// For says what a code is for.
type For struct {
	Plugin bool `json:"plugin,omitempty"`
}

// Joined is the answer.
type Joined struct {
	Key string `json:"key"`
}

// Code pairs one device until it expires.
type Code struct {
	Code  string    `json:"code"`
	Until time.Time `json:"until"`
	For
}

// Device is one that has access.
type Device struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
	Seen  time.Time `json:"seen,omitzero"` // to the hour
	You   bool      `json:"you,omitempty"` // the one that asks
	// May is what a plugin can do. A device has none, and can do everything.
	May []string `json:"may,omitempty"`
}

// Wanted is what a plugin with MayWanted gets. docs/plugins.md describes it.
type Wanted struct {
	Tag string `json:"tag"` // another one means another content
	suggest.Message
}

// Report is what such a plugin sends: how far everything is.
type Report struct {
	Items []suggest.Fetched `json:"items"`
}

// Setup is what the server works with.
type Setup struct {
	Libraries    []Library `json:"libraries"`
	ListenBrainz string    `json:"listenbrainz"`
}

// Library is a config.Library on a server. The server's answers have no login.
type Library struct {
	Name   string `json:"name"`
	Kind   string `json:"kind,omitempty"` // KindPlex; empty for a Subsonic server
	URL    string `json:"url"`
	User   string `json:"user"`
	Salt   string `json:"salt,omitempty"`
	Token  string `json:"token,omitempty"`
	Folder string `json:"folder,omitempty"`
	Apart  bool   `json:"apart,omitempty"`
}

// KindPlex is the kind of a library on a Plex server.
const KindPlex = "plex"

// Plex signs the server in to Plex, with a key that it makes and keeps. Only the
// device that began can go on.
type (
	// PlexCode is what the user types on Plex's page.
	PlexCode struct {
		Code  string    `json:"code"`
		Until time.Time `json:"until"`
	}
	// PlexFound says whether that was done, and where there is music.
	PlexFound struct {
		Typed  bool         `json:"typed"`
		Places []plex.Place `json:"places,omitempty"`
		Error  string       `json:"error,omitempty"` // why it can't go on with this code
	}
	// PlexAddress is where the user says that their Plex server is.
	PlexAddress struct {
		Address string `json:"address"`
	}
)

// Entry says how to sign in. Anybody may ask that.
type Entry struct {
	Login bool `json:"login"` // the music server's login works, not only a code
}

// Of returns what the server has to know about a library.
func Of(l config.Library) Library {
	return Library{Name: l.Name, URL: l.URL, User: l.User, Salt: l.Salt, Token: l.Token, Folder: l.Folder, Apart: l.Apart}
}

// Config is the opposite of Of.
func (l Library) Config() config.Library {
	return config.Library{Name: l.Name, Type: config.TypeSubsonic, URL: l.URL, User: l.User, Salt: l.Salt, Token: l.Token, Folder: l.Folder, Apart: l.Apart}
}

// Failure is the body of an answer that isn't 2xx.
type Failure struct {
	Error string `json:"error"`
}

// Client reaches a server.
type Client struct {
	base, key string
	http      *http.Client
}

// At returns a client for the server at an address, which may lack http://.
func At(address, key string) (*Client, error) {
	base, err := subsonic.CleanAddress(address)
	if err != nil {
		return nil, err
	}
	return &Client{base: base, key: key, http: &http.Client{Timeout: timeout,
		// A redirect would turn what is sent into a question without content.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Address returns where the server is.
func (c *Client) Address() string { return c.base }

// Key returns what gives this device access.
func (c *Client) Key() string { return c.key }

// Pair gets access with a code. After that, the client has a key.
func (c *Client) Pair(ctx context.Context, code, name string) error {
	var j Joined
	err := c.do(ctx, http.MethodPost, "pair", Joining{Code: code, Name: name}, &j)
	return c.join(j, err)
}

// SignIn gets access with the music server's user name and password.
func (c *Client) SignIn(ctx context.Context, user, password, name string) error {
	x := subsonic.NewCredentials(user, password)
	var j Joined
	err := c.do(ctx, http.MethodPost, "signin", Login{Name: name, Subsonic: &SubsonicLogin{User: user, Salt: x.Salt, Token: x.Token}}, &j)
	if err != nil && err.Error() == subsonic.ErrRefused.Error() {
		return subsonic.ErrRefused
	}
	return c.join(j, err)
}

func (c *Client) join(j Joined, err error) error {
	if err != nil {
		return err
	}
	if j.Key == "" {
		return errNone
	}
	c.key = j.Key
	return nil
}

// Sync sends changes and gets what is shared.
func (c *Client) Sync(ctx context.Context, q share.Request) (a share.Reply, err error) {
	return a, c.do(ctx, http.MethodPost, "sync", q, &a)
}

// NewCode returns a code for another device, or for a plugin.
func (c *Client) NewCode(ctx context.Context, what For) (x Code, err error) {
	if err := c.do(ctx, http.MethodPost, "code", what, &x); err != nil {
		return Code{}, err
	}
	if x.For != what {
		return Code{}, errors.New("the idelia server is older and has no codes for plugins. Update it")
	}
	return x, nil
}

// Devices returns those that have access.
func (c *Client) Devices(ctx context.Context) (ds []Device, err error) {
	return ds, c.do(ctx, http.MethodGet, "devices", nil, &ds)
}

// Remove takes a device's access away; "self" is this one.
func (c *Client) Remove(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "devices/"+url.PathEscape(id), nil, nil)
}

// Setup returns what the server works with.
func (c *Client) Setup(ctx context.Context) (s Setup, err error) {
	return s, c.do(ctx, http.MethodGet, "setup", nil, &s)
}

// SetLibrary adds a library, or replaces the one with its name.
func (c *Client) SetLibrary(ctx context.Context, l Library) error {
	return c.do(ctx, http.MethodPut, "setup/library", l, nil)
}

// PlexBegin has the server get a code from Plex.
func (c *Client) PlexBegin(ctx context.Context) (x PlexCode, err error) {
	return x, c.do(ctx, http.MethodPost, "setup/plex", struct{}{}, &x)
}

// PlexLook asks whether the code was typed.
func (c *Client) PlexLook(ctx context.Context) (x PlexFound, err error) {
	if err = c.do(ctx, http.MethodGet, "setup/plex", nil, &x); err != nil && err.Error() == plex.ErrExpired.Error() {
		err = plex.ErrExpired
	}
	return x, err
}

// PlexAt has the server look for Plex at an address.
func (c *Client) PlexAt(ctx context.Context, address string) (x PlexFound, err error) {
	return x, c.do(ctx, http.MethodPut, "setup/plex", PlexAddress{address}, &x)
}

// PlexTake makes one of the places a library of the server.
func (c *Client) PlexTake(ctx context.Context, p plex.Place) (l Library, err error) {
	return l, c.do(ctx, http.MethodPost, "setup/plex/library", p, &l)
}

// Entry says how to sign in. Servers that don't know that take a login.
func (c *Client) Entry(ctx context.Context) Entry {
	x := Entry{Login: true}
	if c.do(ctx, http.MethodGet, "signin", nil, &x) != nil {
		x.Login = true
	}
	return x
}

// SetUser sets the ListenBrainz name.
func (c *Client) SetUser(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodPut, "setup/listenbrainz", name, nil)
}

// Similar returns the names of artists similar to one, by its MusicBrainz ID.
func (c *Client) Similar(ctx context.Context, mbid string) (names []string, err error) {
	return names, c.do(ctx, http.MethodGet, "similar/"+url.PathEscape(mbid), nil, &names)
}

var errNone = errors.New("there is no idelia server at this address")

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+"/api/"+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		r.Header.Set("Authorization", "Bearer "+c.key)
	}
	a, err := c.http.Do(r)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			if u.Timeout() {
				return errors.New("it took too long to answer")
			}
			err = u.Err // without the address
		}
		return err
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, mostAnswer+1))
	if err != nil {
		return fmt.Errorf("its answer broke off: %w", err)
	}
	if len(b) > mostAnswer {
		return errors.New("its answer is too long")
	}
	var f Failure
	switch {
	case a.StatusCode == http.StatusNoContent && out == nil:
		return nil
	case a.StatusCode/100 == 2 && out != nil:
		if Decode(b, out) != nil {
			return errNone
		}
		return nil
	case a.StatusCode/100 == 3:
		if to, err := a.Location(); err == nil {
			return errors.New("the address leads to " + music.Printable(to.Scheme+"://"+to.Host) + "; use that one")
		}
		return errNone
	case json.Unmarshal(b, &f) != nil || f.Error == "":
		if a.StatusCode >= 500 { // of a proxy
			return fmt.Errorf("it isn't running (%d)", a.StatusCode)
		}
		return errNone
	case a.StatusCode == http.StatusUnauthorized:
		return ErrKey
	}
	return errors.New(music.Printable(f.Error))
}
