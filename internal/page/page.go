// Package page knows what a browser lets a page reach.
package page

import (
	"net/netip"
	"net/url"
	"strings"

	"github.com/nrcrast/idelia/internal/subsonic"
)

// Access is whether the page may use devices on the user's network.
type Access int

const (
	Unknown Access = iota // the browser has no such permission, or it doesn't help
	Ask                   // it asks the user when it is needed
	Granted
	Denied
)

// Page is where idelia runs.
type Page struct {
	Secure bool // it came over HTTPS, so what it asks for must as well
	Access Access
}

// The kinds of networks an address can be in, as fetch wants them.
const (
	public   = ""
	home     = "local"
	computer = "loopback"
)

// Space returns the network that a request has to name so that the browser
// allows it without HTTPS, or nothing. A name with a dot could be anywhere;
// the browser checks that it is at home.
func (p Page) Space(address string) string {
	u, err := url.Parse(address)
	if err != nil || !p.Secure || p.Access == Unknown || u.Scheme != "http" {
		return public
	}
	h := u.Hostname()
	if ip, err := netip.ParseAddr(h); err == nil && !ip.IsLoopback() && subsonic.Exposed(address) {
		return public
	}
	if onThisComputer(h) {
		return computer
	}
	return home
}

func onThisComputer(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback() || host == "localhost" || strings.HasSuffix(host, ".localhost")
}

// Reach says what will happen when a server's address is used, if that is
// worth saying, and whether it can't work.
func (p Page) Reach(address string) (note string, blocked bool) {
	base, err := subsonic.CleanAddress(address)
	if err != nil {
		return "", false
	}
	u, _ := url.Parse(base)
	h := u.Hostname()
	if !p.Secure || onThisComputer(h) {
		return "", false
	}
	if u.Scheme == "https" {
		if near := strings.HasSuffix(h, ".ts.net") || !subsonic.Exposed("http://"+u.Host); near && p.Access == Ask {
			return "The browser may ask whether this page can use devices on your network. Allow it.", false
		}
		return "", false
	}
	ip, err := netip.ParseAddr(h)
	switch {
	case err == nil && !ip.IsLoopback() && subsonic.Exposed(base):
		return "The browser blocks this: a server on the internet needs an address with https.", true
	case p.Access == Unknown:
		return "This browser blocks servers without https. Add https to yours, such as with Tailscale Serve, or use Chrome or Edge.", true
	case p.Access == Denied:
		return "The browser doesn't let this page use your network, as you didn't allow it. Change that beside the page's address.", true
	case p.Access == Ask:
		return "The browser will ask whether this page can use devices on your network. Allow it, or idelia can't reach the server.", false
	}
	return "", false
}
