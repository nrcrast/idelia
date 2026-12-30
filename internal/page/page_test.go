package page

import (
	"strings"
	"testing"
)

func TestReach(t *testing.T) {
	chrome, allowed, refused := Page{true, Ask}, Page{true, Granted}, Page{true, Denied}
	firefox, here := Page{Secure: true}, Page{Access: Ask}
	for _, c := range []struct {
		page    Page
		address string
		says    string // a part of it; empty for nothing
		blocked bool
	}{
		{chrome, "nas:4533", "will ask", false},
		{chrome, "http://192.168.1.20:4533", "will ask", false},
		{chrome, "http://nas.local", "will ask", false},
		{chrome, "http://music.example.com", "will ask", false}, // could be at home
		{chrome, "http://203.0.113.9", "on the internet", true},
		{chrome, "https://music.example.com", "", false},
		{chrome, "https://nas.some-tailnet.ts.net", "may ask", false},
		{chrome, "https://192.168.1.20", "may ask", false},
		{chrome, "http://localhost:4533", "", false},
		{chrome, "not an address", "", false},
		{allowed, "nas:4533", "", false},
		{allowed, "https://nas.some-tailnet.ts.net", "", false},
		{refused, "nas:4533", "didn't allow", true},
		{firefox, "nas:4533", "Tailscale Serve", true},
		{firefox, "http://203.0.113.9", "on the internet", true},
		{firefox, "https://nas.some-tailnet.ts.net", "", false},
		{firefox, "http://127.0.0.1:4533", "", false},
		{here, "nas:4533", "", false}, // a page without https may use both
	} {
		note, blocked := c.page.Reach(c.address)
		if blocked != c.blocked || (c.says == "") != (note == "") || !strings.Contains(note, c.says) {
			t.Errorf("%+v, %s: %q, blocked %v", c.page, c.address, note, blocked)
		}
	}
}

func TestSpace(t *testing.T) {
	chrome := Page{true, Ask}
	for address, want := range map[string]string{
		"http://nas:4533/rest/x": "local", "http://10.0.0.2/": "local", "http://music.example.com/": "local",
		"http://203.0.113.9/": "", "https://nas/": "", "http://localhost:4533/": "loopback", "http://[::1]/": "loopback",
	} {
		if got := chrome.Space(address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
	if got := (Page{Secure: true}).Space("http://nas/"); got != "" {
		t.Errorf("without the permission: %q", got)
	}
}
