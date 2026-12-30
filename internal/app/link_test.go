package app

import "testing"

func TestOpenLinkOnlyWeb(t *testing.T) {
	t.Setenv("PATH", "") // nothing can be started
	for _, l := range []string{"file:///etc/passwd", "/bin/sh", "smb://x/y", "-a", ""} {
		if err := openLink(l); err != errNoPage {
			t.Errorf("%q: %v", l, err)
		}
	}
	if err := openLink("https://example.com"); err == errNoPage {
		t.Error(err)
	}
}
