package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/listenbrainz"
	"github.com/nrcrast/idelia/internal/member"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/suggest"
)

// SuggestOptions configures Suggest.
type SuggestOptions struct {
	ConfigPath   string
	CacheDir     string // default: idelia in the user's cache folder
	WeeksPath    string // default: idelia/weeks.json in the user's state folder
	Version      string
	ListenBrainz *listenbrainz.Client // default: the public service
	Now          time.Time            // default: now
	Out, Notes   io.Writer            // the list; progress and warnings
	// ReactionsPath is what the user said about suggestions; default:
	// idelia/reactions.json in the user's state folder.
	ReactionsPath string

	early time.Duration // how much sooner than after a day the services are asked again
	stale bool          // old answers will do if there are no new ones
	old   bool          // set if those were used
}

// tracks is how many a week's list has.
const tracks = 25

// fresh is how long the answers of the services are used again.
const fresh = 24 * time.Hour

const suggestHelp = `idelia suggest prints artists you may like and don't have.
idelia suggest --new prints new releases by artists you like, and similar ones.
idelia suggest --tracks prints this week's tracks by artists you don't know.

It needs your ListenBrainz user name once: idelia suggest --user NAME
ListenBrainz then learns that name, and which artists are looked up.

Settings for all:
  --taste 1-5     1 what you played lately ... 5 what you played in the past (%d)
  --fame 1-5      1 famous artists ... 5 rare ones (%d)
  --without LIST  genres to leave out, such as "country,metal"
  --links         show links to Qobuz, where known
  --refresh       ask again now; otherwise answers are used for a day

For artists and tracks:
  --last-week     with --tracks: the list of the week before
  --count N       how many (%d artists, %d tracks)
                  Other settings make this week's tracks anew; artists of the
                  last four weeks stay away, and no track comes twice.

For new releases:
  --days N        how far back, up to %d (60)
  --coming=false  leave out what isn't out yet
  --similar=false only artists you like
  --singles       singles too
`

// Suggest runs "idelia suggest" with its arguments.
func Suggest(ctx context.Context, o SuggestOptions, args []string) error {
	// The settings of the interface are where the command starts from.
	c, failed := config.Load(o.ConfigPath)
	s := settingsOf(c.Suggestions)
	fs := flag.NewFlagSet("suggest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	isNew := fs.Bool("new", false, "")
	isTracks := fs.Bool("tracks", false, "")
	last := fs.Bool("last-week", false, "")
	user := fs.String("user", "", "")
	fs.IntVar(&s.Taste, "taste", s.Taste, "")
	fs.IntVar(&s.Fame, "fame", s.Fame, "")
	fs.IntVar(&s.Count, "count", s.Count, "")
	without := fs.String("without", strings.Join(s.Without, ","), "")
	links := fs.Bool("links", false, "")
	refresh := fs.Bool("refresh", false, "")
	days := fs.Int("days", daysOf(c.Suggestions), "")
	coming := fs.Bool("coming", !c.Suggestions.OnlyOut, "")
	similar := fs.Bool("similar", !c.Suggestions.OnlyLiked, "")
	singles := fs.Bool("singles", c.Suggestions.Singles, "")
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		_, err := fmt.Fprintf(o.Out, suggestHelp, s.Taste, s.Fame, s.Count, tracks, suggest.Horizon)
		return err
	case err != nil:
		return fmt.Errorf("%w; see idelia suggest --help", err)
	case fs.NArg() > 0:
		return fmt.Errorf("%q isn't a setting; see idelia suggest --help", fs.Arg(0))
	case *isNew && *isTracks:
		return errors.New("choose one of --new and --tracks")
	case *last && !*isTracks:
		return errors.New("--last-week goes with --tracks")
	case s.Taste < 1 || s.Taste > 5 || s.Fame < 1 || s.Fame > 5:
		return errors.New("--taste and --fame go from 1 to 5")
	case s.Count < 1:
		return errors.New("--count has to be 1 or more")
	case *days < 1 || *days > suggest.Horizon:
		return fmt.Errorf("--days goes from 1 to %d", suggest.Horizon)
	}
	s.Without = nil
	for _, g := range strings.Split(*without, ",") {
		if g = strings.TrimSpace(g); g != "" {
			s.Without = append(s.Without, g)
		}
	}
	if *isTracks {
		counted := false
		fs.Visit(func(f *flag.Flag) { counted = counted || f.Name == "count" })
		if !counted {
			s.Count = tracks
		}
	}

	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if *last && c.Server.URL == "" {
		return o.lastWeek(*links)
	}

	if failed != nil {
		return failed
	}
	if *isTracks && c.Server.URL != "" {
		return o.shared(*last, *links)
	}
	name := strings.TrimSpace(*user)
	if name == "" {
		name = c.ListenBrainz
	}
	if name == "" {
		return errors.New("suggestions need your ListenBrainz user name. Run this once:\n  idelia suggest --user NAME")
	}
	if len(c.Libraries) == 0 {
		return errors.New("there is no library yet; start idelia to add one")
	}
	if o.CacheDir == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		o.CacheDir = filepath.Join(dir, "idelia")
	}
	if o.ListenBrainz == nil {
		o.ListenBrainz = listenbrainz.New(o.Version)
	}
	if o.ReactionsPath == "" {
		path, err := statePath("reactions.json")
		if err != nil {
			return err
		}
		o.ReactionsPath = path
	}
	said, _ := loadReactions(o.ReactionsPath)
	s.Skip = said.Skip(nil)
	d, err := o.data(ctx, c, name, *refresh)
	if err != nil {
		return err
	}
	if name != c.ListenBrainz { // it exists
		c.ListenBrainz = name
		if err := config.Save(o.ConfigPath, c); err != nil {
			return fmt.Errorf("the user name can't be saved: %w", err)
		}
	}

	var b strings.Builder
	if *isTracks {
		ts, err := o.week(ctx, d, s, name, *refresh)
		if err != nil {
			return err
		}
		ts = slices.DeleteFunc(slices.Clone(ts), func(t suggest.Track) bool { return said.Hides(t.Artist) })
		printTracks(&b, ts, monday(o.Now), *links)
	} else if *isNew {
		k := suggest.Kinds{From: o.Now.AddDate(0, 0, -*days), To: o.Now, Singles: *singles, Similar: *similar}
		if *coming {
			k.To = o.Now.AddDate(0, 0, suggest.Horizon)
		}
		printFresh(&b, d.Fresh(s, k), o.Now, *links)
	} else {
		printNew(&b, d.New(s), *links)
	}
	_, err = io.WriteString(o.Out, b.String())
	return err
}

// kept is the file with the services' answers.
type kept struct {
	Version int
	For     string // whom and what they are for
	Made    time.Time
	Data    suggest.Data
}

const keptVersion = 3

// data returns the answers for the command, which has to read the libraries.
func (o SuggestOptions) data(ctx context.Context, c config.Config, user string, again bool) (suggest.Data, error) {
	return o.answers(ctx, c, user, again, func() (suggest.Sources, bool, error) {
		from := suggest.Sources{ListenBrainz: o.ListenBrainz, User: user, Now: o.Now}
		whole, read := true, 0
		for _, l := range mixed(c.Libraries) {
			lib, err := open(l, o.CacheDir)
			if err == nil {
				var as []music.Album
				if err = lib.Albums(ctx, func(p []music.Album) { as = p }); err == nil {
					from.Albums = append(from.Albums, as...)
					read++
				}
			}
			if ctx.Err() != nil {
				return from, false, ctx.Err()
			}
			if err != nil {
				whole = false
				fmt.Fprintf(o.Notes, "%s can't be read, so the list may have music you own: %v\n", l.Name, err)
				continue
			}
			if sv, ok := lib.(suggest.Server); ok {
				from.Servers = append(from.Servers, sv)
			}
		}
		if read == 0 {
			return from, false, errors.New("no library can be read")
		}
		return from, whole, nil
	})
}

// mixed leaves out libraries kept apart, unless there are no others.
func mixed(ls []config.Library) []config.Library {
	if m := slices.DeleteFunc(slices.Clone(ls), func(l config.Library) bool { return l.Apart }); len(m) > 0 {
		return m
	}
	return ls
}

// answers returns the services' answers of the last day, or asks again with
// what sources returns, and whether that is everything.
func (o *SuggestOptions) answers(ctx context.Context, c config.Config, user string, again bool, sources func() (suggest.Sources, bool, error)) (suggest.Data, error) {
	path := filepath.Join(o.CacheDir, "suggest.json")
	what := []string{user}
	for _, l := range mixed(c.Libraries) {
		what = append(what, l.Type, l.URL, l.User, l.Path)
		if l.Folder != "" {
			what = append(what, l.Folder)
		}
	}
	k := kept{}
	b, err := os.ReadFile(path)
	there := err == nil && json.Unmarshal(b, &k) == nil && k.Version == keptVersion && k.For == strings.Join(what, "\n")
	if there && !again {
		if age := o.Now.Sub(k.Made); age >= 0 && age < fresh-o.early {
			return k.Data, nil
		}
	}

	fmt.Fprintln(o.Notes, "Asking ListenBrainz and your libraries; this takes up to a minute …")
	from, whole, err := sources()
	var d suggest.Data
	var warn error
	if err == nil {
		d, warn, err = suggest.Gather(ctx, from)
	}
	if err != nil && there && o.stale {
		o.old = true
		return k.Data, nil
	}
	if err != nil {
		return d, err
	}
	if warn != nil {
		whole = false
		fmt.Fprintf(o.Notes, "Similar artists are only from ListenBrainz: %v\n", warn)
	}
	if whole {
		b, err := json.Marshal(kept{Version: keptVersion, For: strings.Join(what, "\n"), Made: o.Now, Data: d})
		if err == nil {
			err = writeFile(path, b)
		}
		if err != nil {
			fmt.Fprintf(o.Notes, "The answers can't be kept for next time: %v\n", err)
		}
	}
	return d, nil
}

// weeks returns the lists that are kept, and their file.
func (o SuggestOptions) weeks() (path string, ws []week, err error) {
	path = o.WeeksPath
	if path == "" {
		if path, err = statePath("weeks.json"); err != nil {
			return "", nil, err
		}
	}
	ws, err = loadWeeks(path)
	return path, ws, err
}

// shared prints the tracks of the week that the server chose.
func (o SuggestOptions) shared(last, links bool) error {
	if last {
		return errors.New("your devices use an idelia server, and it has the earlier lists")
	}
	path := o.WeeksPath
	if path == "" {
		var err error
		if path, err = statePath("weeks.json"); err != nil {
			return err
		}
	}
	var c member.Copy
	b, err := os.ReadFile(filepath.Join(filepath.Dir(path), "shared.json"))
	if err != nil || json.Unmarshal(b, &c) != nil || c.Lists == nil {
		return errors.New("there is no list from the idelia server yet; start idelia once")
	}
	ts := slices.DeleteFunc(slices.Clone(c.Lists.Week), func(t suggest.Track) bool { return c.Shared.Reactions.Hides(t.Artist) })
	var out strings.Builder
	printTracks(&out, ts, c.Lists.Monday, links)
	_, err = io.WriteString(o.Out, out.String())
	return err
}

// lastWeek prints the tracks of the week before, as they were then.
func (o SuggestOptions) lastWeek(links bool) error {
	_, ws, err := o.weeks()
	if err != nil {
		return err
	}
	from := monday(o.Now).AddDate(0, 0, -7)
	for _, w := range ws {
		if w.Monday == from.Format(time.DateOnly) {
			var b strings.Builder
			printTracks(&b, w.Tracks, from, links)
			_, err := io.WriteString(o.Out, b.String())
			return err
		}
	}
	_, err = fmt.Fprintf(o.Out, "No tracks were chosen in the week of %s.\n", from.Format("2 January"))
	return err
}

// week returns this week's tracks: those from before, unless the settings
// are others.
func (o SuggestOptions) week(ctx context.Context, d suggest.Data, s suggest.Settings, user string, again bool) ([]suggest.Track, error) {
	path, ws, err := o.weeks()
	if err != nil {
		return nil, err
	}
	this, before, artists, songs := split(ws, o.Now)
	what := fmt.Sprintf("%s\n%d %d %d %q", user, s.Taste, s.Fame, s.Count, s.Without)
	if this != nil && this.For == what && !again {
		return this.Tracks, nil
	}
	for k := range s.Skip {
		artists[k] = true
	}
	s.Skip, s.Given = artists, songs
	fmt.Fprintln(o.Notes, "Choosing tracks …")
	ts, err := d.Tracks(ctx, s, o.ListenBrainz.Tracks)
	if err != nil || len(ts) == 0 {
		return ts, err
	}
	b, err := json.Marshal(append([]week{{Monday: monday(o.Now).Format(time.DateOnly), For: what, Tracks: ts}}, before...))
	if err == nil {
		err = writeFile(path, b)
	}
	if err != nil {
		fmt.Fprintf(o.Notes, "This week's list can't be kept: %v\n", err)
	}
	return ts, nil
}

func printTracks(b *strings.Builder, ts []suggest.Track, from time.Time, links bool) {
	if len(ts) == 0 {
		b.WriteString("Nothing found with these settings.\n")
		return
	}
	fmt.Fprintf(b, "Tracks for the week of %s\n\n", from.Format("2 January"))
	for i, t := range ts {
		on := ""
		if t.Album != "" {
			on = " · " + t.Album
			if t.Year > 0 {
				on += fmt.Sprintf(" (%d)", t.Year)
			}
		}
		fmt.Fprintf(b, "%3d  %s – %s%s\n     similar to %s\n", i+1, t.Artist, t.Title, on, because(t.Because, false))
		if links && t.Qobuz != "" {
			fmt.Fprintf(b, "     %s\n", t.Qobuz)
		}
	}
}

func printNew(b *strings.Builder, xs []suggest.Suggestion, links bool) {
	if len(xs) == 0 {
		b.WriteString("Nothing found with these settings.\n")
		return
	}
	b.WriteString("New to you\n\n")
	for i, x := range xs {
		about := ""
		if x.Listeners > 0 {
			about = " · " + thousands(x.Listeners) + " listeners"
		}
		if n := min(2, len(x.Genres)); n > 0 {
			about += " · " + strings.Join(x.Genres[:n], ", ")
		}
		fmt.Fprintf(b, "%3d  %s%s\n     similar to %s\n", i+1, x.Name, about, because(x.Because, true))
		if links && x.Qobuz != "" {
			fmt.Fprintf(b, "     %s\n", x.Qobuz)
		}
	}
}

func printFresh(b *strings.Builder, f suggest.Fresh, now time.Time, links bool) {
	if len(f.Liked)+len(f.Similar)+len(f.Reissues) == 0 {
		b.WriteString("Nothing found with these settings.\n")
		return
	}
	today := now.Format(time.DateOnly)
	for _, p := range []struct {
		title string
		list  []suggest.Release
	}{{"By artists you like", f.Liked}, {"By similar artists", f.Similar}, {"Probably reissues", f.Reissues}} {
		if len(p.list) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p.title + "\n\n")
		for _, r := range p.list {
			date := r.Date
			if d, err := time.Parse(time.DateOnly, r.Date); err == nil {
				date = d.Format("_2 Jan")
			}
			more := ""
			if r.Kind != "Album" && !strings.HasSuffix(strings.TrimRight(r.Title, ")"), r.Kind) {
				more = " (" + r.Kind + ")"
			}
			if r.Date > today {
				more += " · coming"
			}
			fmt.Fprintf(b, "  %s  %s – %s%s\n          ", date, r.Artist, r.Title, more)
			if r.Plays > 0 {
				fmt.Fprintf(b, "played %s times\n", thousands(r.Plays))
			} else {
				fmt.Fprintf(b, "similar to %s\n", because(r.Because, false))
			}
			if links && r.Qobuz != "" {
				fmt.Fprintf(b, "          %s\n", r.Qobuz)
			}
		}
	}
}

// because lists the artists that led to something.
func because(rs []suggest.Reason, plays bool) string {
	var out []string
	for _, r := range rs {
		n := r.Name
		if plays && r.Lately {
			n += fmt.Sprintf(" (%d plays lately)", r.Plays)
		} else if plays {
			n += fmt.Sprintf(" (%s plays in all)", thousands(r.Plays))
		}
		out = append(out, n)
	}
	return strings.Join(out, ", ")
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
