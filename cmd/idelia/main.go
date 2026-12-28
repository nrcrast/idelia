// Command idelia plays music from a Navidrome or other Subsonic server in the
// terminal. "idelia suggest" prints music the user may like, and "idelia
// covers" shows how covers look in this terminal.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/listenbrainz"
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
	if err := run(*path, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "idelia:", err)
		os.Exit(1)
	}
}

func run(path string, args []string) error {
	if path == "" {
		var err error
		if path, err = config.DefaultPath(); err != nil {
			return err
		}
	}
	if len(args) > 0 && args[0] == "covers" {
		return cover.Trial(os.Stdout, os.Getenv, lipgloss.ColorProfile())
	}
	if len(args) > 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		switch args[0] {
		case "hub":
			return app.Hub(ctx, app.HubOptions{ConfigPath: path, Version: version, In: os.Stdin, Out: os.Stdout}, args[1:])
		case "suggest":
		default:
			return fmt.Errorf("there is no command %q; there are suggest, hub and covers", args[0])
		}
		return app.Suggest(ctx, app.SuggestOptions{ConfigPath: path, Version: version, Out: os.Stdout, Notes: os.Stderr}, args[1:])
	}
	a, end, err := app.New(app.Options{ConfigPath: path, ListenBrainz: listenbrainz.New(version), Covers: os.Getenv("IDELIA_COVERS")})
	if err != nil {
		return err
	}
	defer end()
	_, err = tea.NewProgram(a, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
