// Command idelia plays music from a Navidrome or other Subsonic server in the
// terminal.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
)

// version is set when building with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version")
	path := flag.String("config", "", "config file (default ~/.config/idelia/config.yaml)")
	flag.Parse()
	if *showVersion {
		fmt.Println("idelia", version)
		return
	}
	if err := run(*path); err != nil {
		fmt.Fprintln(os.Stderr, "idelia:", err)
		os.Exit(1)
	}
}

func run(path string) error {
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			return err
		}
	}
	a, end, err := app.New(app.Options{ConfigPath: path})
	if err != nil {
		return err
	}
	defer end()
	_, err = tea.NewProgram(a, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
