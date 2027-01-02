package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// scanTime is how long a server may look for new files before idelia no longer
// waits for it.
const scanTime = time.Hour

// scanner is a library on a server that can look for new files.
type scanner interface {
	Scan(ctx context.Context) error
}

type scannedMsg struct {
	shelf *shelf
	err   error
}

// scan makes the servers shown look for new files. Each is read again when it
// is done; folders are read again at once.
func (a *App) scan() tea.Cmd {
	var cmds []tea.Cmd
	var names []string
	for i, sh := range a.view() {
		l, ok := sh.lib.(scanner)
		if !ok {
			cmds = append(cmds, a.again(sh))
			continue
		}
		if slices.ContainsFunc(a.view()[:i], func(x *shelf) bool { return a.home(x) == a.home(sh) }) {
			continue // the server is already asked, and tells when it is done
		}
		names = append(names, sh.name())
		if sh.scanning {
			continue
		}
		sh.scanning = true
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), scanTime)
			defer cancel()
			return scannedMsg{sh, l.Scan(ctx)}
		})
	}
	text := "Reading the folder again…"
	if len(names) > 0 {
		text = "Scanning " + strings.Join(names, " and ") + " for new files. You can go on meanwhile."
	}
	return tea.Batch(append(cmds, a.say(text, false))...)
}

func (a *App) scanned(m scannedMsg) tea.Cmd {
	m.shelf.scanning = false
	if m.err != nil {
		return a.say(m.shelf.name()+" couldn't scan for new files: "+m.err.Error(), true)
	}
	for _, sh := range a.shelves {
		if sh == m.shelf {
			cmd := a.again(sh)
			if a.tab == tabPlaylists {
				cmd = tea.Batch(cmd, a.loadPlaylists(sh.name()))
			}
			return cmd
		}
	}
	return nil // it was removed meanwhile
}

// again reads a library again, and then tells how many albums are new.
func (a *App) again(sh *shelf) tea.Cmd {
	sh.before = map[string]bool{}
	for _, al := range sh.albums {
		sh.before[al.ID] = true
	}
	a.forgetTracks()
	return tea.Batch(a.load(sh), a.moved())
}

// news tells what came with reading a library again, if it was for that.
func (a *App) news(sh *shelf) tea.Cmd {
	if sh.before == nil {
		return nil
	}
	n := 0
	for _, al := range sh.albums {
		if !sh.before[al.ID] {
			n++
		}
	}
	sh.before = nil
	if n == 0 {
		return a.say(sh.name()+" is up to date. There are no new albums", false)
	}
	return a.say(sh.name()+" has "+newAlbums(n), false)
}
