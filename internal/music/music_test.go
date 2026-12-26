package music

import "testing"

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Björk": "bjork", "  AC/DC ": "ac dc", "Don't Look": "dont look", "Don’t": "dont", "Sigur Rós – ( )": "sigur ros", "椎名林檎": "椎名林檎", "()": "",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrintable(t *testing.T) {
	if got := Printable("a\x1b[2J\nb\u009bc"); got != "a[2J bc" {
		t.Errorf("got %q", got)
	}
}
