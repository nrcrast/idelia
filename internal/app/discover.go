package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

// settingsOf returns how the user tuned the suggestions.
func settingsOf(c config.Suggestions) suggest.Settings {
	s := suggest.Default
	if c.Taste >= 1 && c.Taste <= 5 {
		s.Taste = c.Taste
	}
	if c.Fame >= 1 && c.Fame <= 5 {
		s.Fame = c.Fame
	}
	s.Without = c.Without
	return s
}

func daysOf(c config.Suggestions) int {
	if c.Days < 1 || c.Days > suggest.Horizon {
		return 60
	}
	return c.Days
}

func kindsOf(c config.Suggestions, now time.Time) suggest.Kinds {
	k := suggest.Kinds{From: now.AddDate(0, 0, -daysOf(c)), To: now, Singles: c.Singles, Similar: !c.OnlyLiked}
	if !c.OnlyOut {
		k.To = now.AddDate(0, 0, suggest.Horizon)
	}
	return k
}

// lists makes all lists for the interface.
func (o SuggestOptions) lists(ctx context.Context, q ui.Question) (suggest.Lists, error) {
	var notes strings.Builder
	o.Notes, o.stale = &notes, true
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	user := q.Config.ListenBrainz
	d, err := o.answers(ctx, q.Config, user, q.Again, func() (suggest.Sources, bool, error) {
		if !q.Whole {
			return suggest.Sources{}, false, errors.New("this needs all libraries, and one can't be read")
		}
		return suggest.Sources{ListenBrainz: o.ListenBrainz, User: user, Now: o.Now, Albums: q.Albums, Servers: q.Servers}, true, nil
	})
	if err != nil {
		return suggest.Lists{}, err
	}
	s := settingsOf(q.Config.Suggestions)
	s.Skip = q.Reactions.Skip(nil)
	l := suggest.Lists{Monday: monday(o.Now), Fresh: d.Fresh(s, kindsOf(q.Config.Suggestions, o.Now)), Artists: d.New(s)}
	s.Count = tracks
	l.Week, err = o.week(ctx, d, s, user, false)
	if err != nil {
		l.Note = "This week's tracks are missing: " + err.Error()
	} else if o.old {
		l.Note = "ListenBrainz can't be asked now; this is from before"
	}
	return l, nil
}

// loadReactions returns what the user said about suggestions, and a function to
// save it. A file that can't be read is left as it is.
func loadReactions(path string) (suggest.Reactions, func(suggest.Reactions) error) {
	var r suggest.Reactions
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return suggest.Reactions{}, func(suggest.Reactions) error { return errors.New(path + " can't be read") }
	}
	return r, func(r suggest.Reactions) error {
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		return writeFile(path, b)
	}
}

var errNoPage = errors.New("this isn't the address of a page")

// openLink shows a page in the user's browser. Anything else could start other
// programs.
func openLink(link string) error {
	if u, err := url.Parse(link); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return errNoPage
	}
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	} else if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("there is no browser here") // or one in this very terminal
	}
	c := exec.Command(name, link)
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second): // some stay for as long as the browser
		return nil
	}
}
