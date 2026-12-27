package music

import "testing"

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Björk": "bjork", "  AC/DC ": "ac dc", "Don't Look": "dont look", "Don’t": "dont", "Sigur Rós – ( )": "sigur ros", "椎名林檎": "椎名林檎", "()": "",
		"R.E.M.": "rem", "r.e.m": "rem", "R E M": "rem", "REM": "rem", "J. S. Bach": "js bach", "J.S. Bach": "js bach", "Vitamin C": "vitamin c", "Mr. E": "mr e",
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

func TestCloseness(t *testing.T) {
	for name, want := range map[string]int{"R.E.M.": 0, "The Remains": 1, "Supremes": 2} {
		if got := Closeness([]string{"rem"}, name); got != want {
			t.Errorf("%s: %d, want %d", name, got, want)
		}
	}
}
