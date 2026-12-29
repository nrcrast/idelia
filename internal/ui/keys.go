package ui

import (
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var named = map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "right": tea.KeyRight}

// pressed returns the message for a key with a name, as if it was pressed.
func pressed(name string) tea.KeyPressMsg {
	if name == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	code, _ := utf8.DecodeRuneInString(name)
	return tea.KeyPressMsg{Code: code, Text: name}
}

// newField returns a field to type into. A static one has no blinking cursor.
func newField(limit, width int, static bool) textinput.Model {
	in := textinput.New()
	in.Prompt, in.CharLimit = "", limit
	in.SetWidth(width)
	look := textinput.StyleState{Placeholder: lipgloss.NewStyle().Foreground(lipgloss.Color("240"))}
	in.SetStyles(textinput.Styles{Focused: look, Blurred: look, Cursor: textinput.CursorStyle{Blink: !static}})
	return in
}
