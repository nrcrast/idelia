package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/member"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/ui"
)

// joined is this computer as a member of a server, if it is one.
type joined struct {
	mu sync.Mutex
	m  *member.Member
}

// leave ends the membership. A sync that is still under way keeps nothing then.
func (j *joined) leave() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.m != nil {
		j.m.Close()
	}
	j.m = nil
}

// sharing returns what the screens use to keep and get what may be shared:
// alone or with a server, as the config says. It ends what j was before.
func (o Options) sharing(c config.Config, j *joined) (ui.Sharing, error) {
	dir := filepath.Dir(o.QueuePath)
	copied, weeks := filepath.Join(dir, "shared.json"), filepath.Join(dir, "weeks.json")
	var s ui.Sharing
	s.Stations, s.SaveStations = loadStations(o.StationsPath)
	s.Reactions, s.SaveReactions = loadReactions(o.ReactionsPath)
	s.Save = func(c config.Config) error { return config.Save(o.ConfigPath, c) }
	if c.Server.URL == "" {
		j.leave()
		// The files above are newer than the copy from now on.
		_ = os.Remove(copied)
		if o.ListenBrainz != nil {
			sg := SuggestOptions{CacheDir: o.CacheDir, WeeksPath: weeks, ListenBrainz: o.ListenBrainz}
			if o.Now != nil {
				sg.Now = o.Now()
			}
			s.Discover = sg.lists
		}
		s.HandOver = handOver(filepath.Join(dir, "handed.json"))
		return s, nil
	}

	// The server makes the lists and hands them over.
	x, err := api.At(c.Server.URL, c.Server.Key)
	if err != nil {
		return s, err
	}
	j.leave()
	s.Server = x
	keepReactions, keepStations := s.SaveReactions, s.SaveStations
	before, _ := loadWeeks(weeks)
	name, _ := os.Hostname()
	m := member.Join(member.Options{Send: x.Sync, Store: inFile(copied), Name: name, Weeks: before,
		Has:  share.Shared{Reactions: s.Reactions, Stations: s.Stations, Suggestions: &c.Suggestions},
		Keep: func(x share.Shared) { _, _ = keepReactions(x.Reactions), keepStations(x.Stations) }})
	m.Share(&s)
	j.mu.Lock()
	defer j.mu.Unlock()
	j.m = m
	return s, nil
}

// inFile keeps a member's copy in a file.
type inFile string

func (f inFile) Load() ([]byte, error) { return os.ReadFile(string(f)) }
func (f inFile) Save(b []byte) error   { return writeFile(string(f), b) }

// pair gives this computer access to a server.
func pair(ctx context.Context, address, code string) (config.Server, error) {
	c, err := api.At(address, "")
	if err != nil {
		return config.Server{}, err
	}
	name, _ := os.Hostname()
	if err := c.Pair(ctx, code, name); err != nil {
		return config.Server{}, err
	}
	return config.Server{URL: c.Address(), Key: c.Key()}, nil
}
