// Package plex is a client for Plex: for signing in at plex.tv, and for the
// music on a Plex Media Server.
package plex

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/file"
	"github.com/nrcrast/idelia/internal/music"
)

const (
	// Link is where the user types the code.
	Link = "https://plex.tv/link"

	accounts = "https://clients.plex.tv"
	product  = "idelia"

	// Access is renewed after renewAfter, so that it is never old.
	renewAfter = 3 * 24 * time.Hour
	again      = time.Hour        // until the next try, if plex.tv can't be reached
	rest       = 20 * time.Second // between renewals that somebody waits for

	mostAccount = 8 << 20
)

var (
	// ErrRefused means that Plex doesn't accept this device any more.
	ErrRefused = music.Refused("Plex doesn't accept idelia any more; add the library again")
	// ErrExpired means that nobody typed the code in time.
	ErrExpired = errors.New("the code has expired")
	errRenew   = music.Unreachable("the access to Plex has to be renewed, and plex.tv can't be reached")
)

var encoded = base64.RawURLEncoding

// Device is one that the user has let into their Plex account. It is as good
// as the account's password, so treat it as a secret.
type Device struct {
	ID  string // as Plex lists it
	Key string // the seed of an Ed25519 key
}

// NewDevice returns a device that Plex doesn't know yet.
func NewDevice() Device {
	id, seed := make([]byte, 16), make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(id) // never fail
	_, _ = rand.Read(seed)
	return Device{ID: fmt.Sprintf("%x", id), Key: encoded.EncodeToString(seed)}
}

func (d Device) private() (ed25519.PrivateKey, error) {
	seed, err := encoded.DecodeString(d.Key)
	if err != nil || len(seed) != ed25519.SeedSize || d.ID == "" {
		return nil, errors.New("the key for Plex can't be read; add the library again")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// keyID names a public key.
func keyID(k ed25519.PublicKey) string {
	sum := sha256.Sum256(k)
	return encoded.EncodeToString(sum[:])
}

// signed returns a JSON Web Token by the device, for plex.tv.
func (d Device) signed(now time.Time, more map[string]any) (string, error) {
	k, err := d.private()
	if err != nil {
		return "", err
	}
	claims := map[string]any{"aud": "plex.tv", "iss": d.ID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}
	for name, v := range more {
		claims[name] = v
	}
	head, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT", "kid": keyID(k.Public().(ed25519.PublicKey))})
	body, _ := json.Marshal(claims)
	text := encoded.EncodeToString(head) + "." + encoded.EncodeToString(body)
	return text + "." + encoded.EncodeToString(ed25519.Sign(k, []byte(text))), nil
}

// Account is plex.tv, for one device.
type Account struct {
	Device Device
	At     string           // default plex.tv; for tests
	Now    func() time.Time // default time.Now
}

func (a Account) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// Code is what the user types at Link.
type Code struct {
	Text  string
	Until time.Time
	id    int64
}

// Begin gets a code.
func (a Account) Begin(ctx context.Context) (Code, error) {
	k, err := a.Device.private()
	if err != nil {
		return Code{}, err
	}
	pub := k.Public().(ed25519.PublicKey)
	var r struct {
		ID      int64  `json:"id"`
		Code    string `json:"code"`
		Seconds int    `json:"expiresIn"`
	}
	jwk := map[string]string{"kty": "OKP", "crv": "Ed25519", "x": encoded.EncodeToString(pub), "kid": keyID(pub), "use": "sig", "alg": "EdDSA"}
	if err := a.call(ctx, http.MethodPost, "/api/v2/pins", "", map[string]any{"jwk": jwk, "strong": false}, &r); err != nil {
		return Code{}, err
	}
	if r.Code == "" || r.ID == 0 {
		return Code{}, errors.New("plex.tv gave no code")
	}
	left := time.Duration(r.Seconds) * time.Second
	if left <= 0 {
		left = 15 * time.Minute
	}
	return Code{Text: music.Printable(r.Code), Until: a.now().Add(left), id: r.ID}, nil
}

// Typed returns the access to plex.tv once the user has typed the code, and "" before.
func (a Account) Typed(ctx context.Context, c Code) (string, error) {
	if !a.now().Before(c.Until) {
		return "", ErrExpired
	}
	jwt, err := a.Device.signed(a.now(), nil)
	if err != nil {
		return "", err
	}
	var r struct {
		Token string `json:"authToken"`
	}
	err = a.call(ctx, http.MethodGet, "/api/v2/pins/"+strconv.FormatInt(c.id, 10)+"?"+url.Values{"deviceJWT": {jwt}}.Encode(), "", nil, &r)
	if errors.Is(err, errNotThere) {
		return "", ErrExpired
	}
	return r.Token, err
}

// renew gets new access to plex.tv with the device's key.
func (a Account) renew(ctx context.Context) (string, error) {
	var n struct {
		Nonce string `json:"nonce"`
	}
	if err := a.call(ctx, http.MethodGet, "/api/v2/auth/nonce", "", nil, &n); err != nil {
		return "", err
	}
	// Nothing about the user is asked for.
	jwt, err := a.Device.signed(a.now(), map[string]any{"nonce": n.Nonce, "scope": ""})
	if err != nil {
		return "", err
	}
	var r struct {
		Token string `json:"auth_token"`
	}
	if err := a.call(ctx, http.MethodPost, "/api/v2/auth/token", "", map[string]string{"jwt": jwt}, &r); err != nil {
		return "", err
	}
	if r.Token == "" {
		return "", errors.New("plex.tv gave no access")
	}
	return r.Token, nil
}

// Host is a Plex Media Server of the user's.
type Host struct {
	Name, ID  string
	Addresses []string // the best ones first
	Token     string   // the access to it
}

// Hosts returns the user's own servers.
func (a Account) Hosts(ctx context.Context, token string) ([]Host, error) {
	var rs []struct {
		Name        string `json:"name"`
		ID          string `json:"clientIdentifier"`
		Provides    string `json:"provides"`
		Owned       bool   `json:"owned"`
		Token       string `json:"accessToken"`
		Connections []struct {
			URI      string `json:"uri"`
			Protocol string `json:"protocol"`
			Local    bool   `json:"local"`
			Relay    bool   `json:"relay"`
		} `json:"connections"`
	}
	if err := a.call(ctx, http.MethodGet, "/api/v2/resources?includeHttps=1", token, nil, &rs); err != nil {
		return nil, err
	}
	var out []Host
	for _, r := range rs {
		if !r.Owned || !slices.Contains(strings.Split(r.Provides, ","), "server") {
			continue
		}
		cs := slices.DeleteFunc(r.Connections, func(c struct {
			URI      string `json:"uri"`
			Protocol string `json:"protocol"`
			Local    bool   `json:"local"`
			Relay    bool   `json:"relay"`
		}) bool {
			return c.Relay || !c.Local && c.Protocol != "https"
		})
		h := Host{Name: cmp.Or(music.Printable(r.Name), "Plex"), ID: r.ID, Token: r.Token}
		for _, home := range []bool{true, false} {
			for _, c := range cs {
				if c.Local == home {
					h.Addresses = append(h.Addresses, c.URI)
				}
			}
		}
		out = append(out, h)
	}
	return out, nil
}

var errNotThere = errors.New("plex.tv doesn't know that")

// call asks plex.tv. Its errors never hold the address, which can have a
// signature in it.
func (a Account) call(ctx context.Context, verb, path, token string, body, into any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, verb, cmp.Or(a.At, accounts)+path, send)
	if err != nil {
		return errors.New("plex.tv can't be asked")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	about(req, a.Device.ID, token)
	resp, err := client.Do(req)
	if err != nil {
		return withoutAddress("plex.tv", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusNotFound:
		return errNotThere
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity, statusEnded:
		return ErrRefused
	default:
		return music.Unreachable("plex.tv answered " + music.Printable(resp.Status))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, mostAccount)).Decode(into); err != nil {
		return music.Unreachable("plex.tv's answer can't be read")
	}
	return nil
}

// about says who asks.
func about(req *http.Request, device, token string) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Product", product)
	req.Header.Set("X-Plex-Client-Identifier", device)
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
}

// Access is what opens one server for a device. plex.tv hands it out to the
// device's own access, which lasts 7 days; how long this one does, Plex doesn't
// say. So it is fetched again now and then, and when the server refuses it. It
// is safe for concurrent use.
type Access struct {
	account Account
	host    string // the server's ID
	file    string // where it is kept; "" for nowhere

	mu     sync.Mutex
	token  string
	since  time.Time
	tried  time.Time     // the last time that it was to be fetched early
	asking chan struct{} // closed when the renewal that runs is over
	failed error         // of the last renewal
	asked  time.Time     // when it began
}

type kept struct {
	Token string    `json:"token"`
	Since time.Time `json:"since"`
}

// NewAccess returns the access of a device to a server, as far as the file has
// it.
func NewAccess(a Account, host, file string) *Access {
	x := &Access{account: a, host: host, file: file}
	if file != "" {
		if b, err := os.ReadFile(file); err == nil {
			var k kept
			if json.Unmarshal(b, &k) == nil {
				x.token, x.since = k.Token, k.Since
			}
		}
	}
	return x
}

// Start keeps the access that came with signing in.
func (x *Access) Start(token string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.keep(token)
}

// Forget deletes the access from this computer.
func (x *Access) Forget() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.token = ""
	if x.file != "" {
		_ = os.Remove(x.file)
	}
	x.file = ""
}

func (x *Access) keep(token string) {
	x.token, x.since, x.tried = token, x.account.now(), time.Time{}
	if x.file == "" {
		return
	}
	if b, err := json.Marshal(kept{x.token, x.since}); err == nil {
		_ = file.Write(x.file, b) // without it, the next start renews
	}
}

// Token returns the access. After some days it is renewed in the background;
// only without any does anyone wait.
func (x *Access) Token(ctx context.Context) (string, error) {
	x.mu.Lock()
	if x.token == "" {
		x.mu.Unlock()
		return x.Renew(ctx, "")
	}
	defer x.mu.Unlock()
	if now := x.account.now(); now.Sub(x.since) > renewAfter && x.asking == nil && now.Sub(x.tried) >= again {
		x.tried = now
		x.ask()
	}
	return x.token, nil
}

// Renew replaces access that was refused. If somebody else has done so
// meanwhile, that one is returned.
func (x *Access) Renew(ctx context.Context, old string) (string, error) {
	x.mu.Lock()
	if x.token != old && x.token != "" {
		defer x.mu.Unlock()
		return x.token, nil
	}
	if x.asking == nil {
		if x.account.now().Sub(x.asked) < rest { // it has just been tried
			defer x.mu.Unlock()
			if x.failed == nil || errors.Is(x.failed, music.ErrRefused) {
				return "", ErrRefused
			}
			return "", errRenew
		}
		x.ask()
	}
	done := x.asking
	x.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	switch {
	case x.failed == nil:
		return x.token, nil // it may be the same one, which the server knows by now
	case errors.Is(x.failed, music.ErrRefused):
		return "", ErrRefused
	}
	return "", errRenew
}

// ask renews the access. x.mu is held.
func (x *Access) ask() {
	done := make(chan struct{})
	x.asking, x.asked = done, x.account.now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		token, err := x.fetch(ctx)
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.failed = err; err == nil {
			x.keep(token)
		}
		x.asking = nil
		close(done)
	}()
}

func (x *Access) fetch(ctx context.Context) (string, error) {
	own, err := x.account.renew(ctx)
	if err != nil {
		return "", err
	}
	hs, err := x.account.Hosts(ctx, own)
	if err != nil {
		return "", err
	}
	for _, h := range hs {
		if h.ID == x.host && h.Token != "" {
			return h.Token, nil
		}
	}
	return "", ErrRefused
}
