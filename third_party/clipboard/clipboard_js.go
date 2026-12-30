//go:build js

package clipboard

import "errors"

// Pasting works through the page, which passes the text on as typed.

var errPage = errors.New("a page can't use the clipboard this way")

func readAll() (string, error) { return "", errPage }

func writeAll(string) error { return errPage }
