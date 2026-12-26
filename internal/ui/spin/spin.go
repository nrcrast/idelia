// Package spin holds the activity spinner's frames. Each owner keeps its
// own frame counter and tick message type (the App broadcasts messages to
// every tab, so a shared type would make every spinner turn faster).
package spin

import "github.com/charmbracelet/bubbles/spinner"

// Interval is how often a spinner moves to its next frame.
var Interval = spinner.MiniDot.FPS

// Frame returns the spinner frame for counter i.
func Frame(i int) string {
	f := spinner.MiniDot.Frames
	return f[((i%len(f))+len(f))%len(f)]
}
