// Command demo runs idelia with an invented library, to try it and for the
// recordings in the docs. It makes no sound, and keeps nothing.
package main

import (
	"flag"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/nrcrast/idelia/internal/app"
	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/demo"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/subsonic"
	"github.com/nrcrast/idelia/internal/subsonictest"
	"github.com/nrcrast/idelia/internal/ui/theme"
)

func main() {
	day := flag.String("day", "", "the day it is, such as 2026-06-17 (default today)")
	flag.Parse()
	if err := run(*day); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(day string) error {
	now := time.Now
	if day != "" {
		d, err := time.ParseInLocation(time.DateOnly, day, time.Local)
		if err != nil {
			return err
		}
		now = func() time.Time { return d }
	}
	dir, err := os.MkdirTemp("", "idelia-demo")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	srv := demo.Start()
	defer srv.Close()
	lb := httptest.NewServer(demo.ListenBrainz(now))
	defer lb.Close()

	cred := subsonic.NewCredentials(subsonictest.User, subsonictest.Password)
	o := app.Options{ConfigPath: filepath.Join(dir, "config.yaml"), CacheDir: filepath.Join(dir, "cache"), QueuePath: filepath.Join(dir, "state", "queue.json"),
		ListenBrainz: listenbrainz.At(lb.URL, lb.URL, "demo"), MPVArgs: []string{"--ao=null"}, Covers: os.Getenv("IDELIA_COVERS"), Now: now,
		OpenLink: func(string) error { return fmt.Errorf("the demo opens no browser") },
		Look:     theme.Terminal{Dark: lipgloss.HasDarkBackground(os.Stdin, os.Stdout), Colours: colorprofile.Detect(os.Stdout, os.Environ())}}
	if err := config.Save(o.ConfigPath, config.Config{ListenBrainz: demo.User, Libraries: []config.Library{
		{Name: "Home server", Type: config.TypeSubsonic, URL: srv.URL, User: cred.User, Salt: cred.Salt, Token: cred.Token}}}); err != nil {
		return err
	}
	a, end, err := app.New(o)
	if err != nil {
		return err
	}
	defer end()
	_, err = tea.NewProgram(a).Run()
	return err
}
