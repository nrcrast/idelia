// Command idelia plays music from a Navidrome or other Subsonic server in the
// terminal. "idelia suggest" prints music the user may like, and "idelia
// covers" shows how covers look in this terminal. "idelia serve" is the server
// that several devices share things through, and "idelia pair" lets one in.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/cover"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/ui/theme"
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
	colours := colorprofile.Detect(os.Stdout, os.Environ())
	if len(args) > 0 && args[0] == "covers" {
		return cover.Trial(os.Stdout, os.Getenv, colours)
	}
	if len(args) > 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		switch args[0] {
		case "serve":
			ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM) // from Docker
			defer stop()
			return app.Serve(ctx, app.ServeOptions{Version: version, Out: os.Stdout}, args[1:])
		case "pair":
			return app.Pair(app.ServeOptions{Out: os.Stdout}, args[1:])
		case "suggest":
		default:
			return fmt.Errorf("there is no command %q; there are suggest, serve, pair and covers", args[0])
		}
		return app.Suggest(ctx, app.SuggestOptions{ConfigPath: path, Version: version, Out: os.Stdout, Notes: os.Stderr}, args[1:])
	}
	a, end, err := app.New(app.Options{ConfigPath: path, ListenBrainz: listenbrainz.New(version), Covers: os.Getenv("IDELIA_COVERS"),
		Look: theme.Terminal{Dark: lipgloss.HasDarkBackground(os.Stdin, os.Stdout), Colours: colours}})
	if err != nil {
		return err
	}
	defer end()
	_, err = tea.NewProgram(a).Run()
	return err
}
