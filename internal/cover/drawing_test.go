package cover

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

type drawing string

func (d drawing) Init() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tea.Quit() })
}
func (d drawing) Update(tea.Msg) (tea.Model, tea.Cmd) { return d, nil }
func (d drawing) View() tea.View                      { return tea.NewView(string(d)) }

// Bubble Tea draws the screen its own way, and has to leave the characters
// that stand for a picture as they are: each cell with its row and column.
func TestPictureSurvivesDrawing(t *testing.T) {
	const w, h, id = 60, 20, 0x123456
	var out bytes.Buffer
	d := drawing(lipgloss.JoinHorizontal(lipgloss.Top, "│ ", Text(id, w, h), " │"))
	if got := lipgloss.Width(string(d)); got != w+4 {
		t.Errorf("%d columns wide, not %d", got, w+4)
	}
	_, err := tea.NewProgram(d, tea.WithInput(nil), tea.WithOutput(&out), tea.WithoutSignalHandler(), tea.WithWindowSize(100, 30),
		tea.WithEnvironment([]string{"TERM=xterm-ghostty"}), tea.WithColorProfile(colorprofile.TrueColor)).Run()
	if err != nil {
		t.Fatal(err)
	}
	all := out.String()
	for y := range h {
		_, row, ok := strings.Cut(all, "\x1b[38;2;18;52;86m"+string(placeholder)+string(marks[y])+string(marks[0]))
		if !ok {
			t.Fatalf("row %d doesn't start in the picture's colour", y)
		}
		for x := 1; x < w; x++ {
			cell := string(placeholder) + string(marks[y]) + string(marks[x])
			if !strings.HasPrefix(row, cell) {
				t.Fatalf("row %d, column %d: %.20q", y, x, row)
			}
			row = row[len(cell):]
		}
	}
}
