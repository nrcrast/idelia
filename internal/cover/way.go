package cover

import (
	"slices"
	"strings"

	"github.com/muesli/termenv"
)

// Way is how covers are drawn. Its values are those in the config file.
type Way string

const (
	Auto     Way = "" // whatever the terminal can do
	Pictures Way = "pictures"
	Coarse   Way = "coarse"
	Off      Way = "off"
)

// Ways are all, in the order of the settings.
var Ways = []Way{Auto, Pictures, Coarse, Off}

// Parse reads a name of a way; "auto" is one of Auto. An unknown one is Auto.
func Parse(s string) (w Way, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "auto" || s == "automatic" {
		return Auto, true
	}
	if slices.Contains(Ways, Way(s)) {
		return Way(s), true
	}
	return Auto, false
}

// Best returns the best way that a terminal is known to support, by what it
// says about itself in the environment.
func Best(getenv func(string) string, colours termenv.Profile) Way {
	term, program := getenv("TERM"), strings.ToLower(getenv("TERM_PROGRAM"))
	inside := getenv("TMUX") != "" || getenv("STY") != "" || strings.HasPrefix(term, "tmux") || strings.HasPrefix(term, "screen")
	switch {
	case colours == termenv.Ascii || colours == termenv.ANSI: // too few for either
		return Off
	case inside: // these keep pictures from the terminal
		return Coarse
	case colours == termenv.TrueColor && (term == "xterm-kitty" || term == "xterm-ghostty" || program == "ghostty"):
		return Pictures
	}
	return Coarse
}
