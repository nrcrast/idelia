package ui

import "testing"

// What comes from the background doesn't replace the answer to a key.
func TestNewsWaits(t *testing.T) {
	a := &App{}
	a.begin("Looking…")
	a.tellNews("found")
	if a.notice != "found" {
		t.Errorf("after what it is about: %q", a.notice)
	}
	a.begin("Looking…")
	a.say("Press x again", false)
	if cmd := a.tellNews("found"); a.notice != "Press x again" || cmd == nil {
		t.Errorf("over a question: %q", a.notice)
	}
	a.notice = ""
	a.tellNews("found")
	if a.notice != "found" {
		t.Errorf("afterwards: %q", a.notice)
	}
}
