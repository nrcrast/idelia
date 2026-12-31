package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/page"
	"github.com/nrcrast/idelia/internal/subsonictest"
)

// A new browser signs in as with the music server, and shows a code for a program.
func TestSignInToPage(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := newServer(t)
	browser, tab := &memory{}, &memory{}
	s := openPage(t, page.Kept{Tab: tab, Browser: browser}, h.web.URL)
	s.sees("Sign in with", "User name", "The login of your music server", "[ Sign in ]")
	s.paste("somebody")
	s.press("enter")
	s.paste(subsonictest.Password)
	s.press("enter")
	s.sees("refused the user name or password")
	s.press("up")
	for range "somebody" {
		s.press("backspace")
	}
	s.paste(subsonictest.User)
	s.press("enter")
	s.paste(subsonictest.Password)
	s.press("enter")
	s.sees("1 Home")
	s.press("2")
	s.sees("Alpha")
	login := mustLoad(t, h.dir+"/config.yaml").Libraries[0]
	for _, secret := range []string{subsonictest.Password, login.Token} {
		if tab.has(secret) || browser.has(secret) {
			t.Error("the browser has the login")
		}
	}

	s.toServer()
	s.sees("Pair a program")
	s.press("g", "down", "enter")
	s.sees("Code for a program that fetches music", "works once, until")
	code := aCode.FindString(s.now())
	r := &robot{t: t, url: h.web.URL}
	var got struct{ Key string }
	r.call("POST", "/api/pair", map[string]any{"code": code, "name": "robot", "fetcher": true}, &got)
	if got.Key == "" {
		t.Error("the program isn't paired")
	}
	files, _ := filepath.Glob(h.dir + "/*.json")
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), subsonictest.Password) {
			t.Error("kept in " + f)
		}
	}
}

func TestSignInToNewServer(t *testing.T) {
	t.Parallel()
	needMPV(t)
	h := emptyServer(t)
	h.run(t)
	s := openPage(t, page.Kept{Tab: &memory{}, Browser: &memory{}}, h.web.URL)
	s.sees("User name")
	s.paste(subsonictest.User)
	s.press("enter")
	s.paste(subsonictest.Password)
	s.press("enter")
	s.sees("doesn't know your music server yet")
}
