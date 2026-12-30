package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/share"
	"github.com/nrcrast/idelia/internal/suggest"
	"github.com/nrcrast/idelia/internal/ui"
)

// sharing returns what the screens use to keep and get what may be shared:
// alone or with a server, as the config says.
func (o Options) sharing(c config.Config) (ui.Sharing, error) {
	dir := filepath.Dir(o.QueuePath)
	copied, weeks := filepath.Join(dir, "shared.json"), filepath.Join(dir, "weeks.json")
	var s ui.Sharing
	s.Stations, s.SaveStations = loadStations(o.StationsPath)
	s.Reactions, s.SaveReactions = loadReactions(o.ReactionsPath)
	s.Save = func(c config.Config) error { return config.Save(o.ConfigPath, c) }
	if c.Server.URL == "" {
		// The files above are newer than the copy from now on.
		_ = os.Remove(copied)
		if o.ListenBrainz != nil {
			s.Discover = SuggestOptions{CacheDir: o.CacheDir, WeeksPath: weeks, ListenBrainz: o.ListenBrainz}.lists
		}
		s.HandOver = handOver(filepath.Join(dir, "handed.json"))
		return s, nil
	}

	// The server makes the lists and hands them over.
	x, err := api.At(c.Server.URL, c.Server.Key)
	if err != nil {
		return s, err
	}
	s.Server = x
	keepReactions, keepStations, alone := s.SaveReactions, s.SaveStations, s.Save
	before, _ := loadWeeks(weeks)
	with := join(x.Sync, copied, share.Shared{Reactions: s.Reactions, Stations: s.Stations, Suggestions: &c.Suggestions}, before,
		func(x share.Shared) { _, _ = keepReactions(x.Reactions), keepStations(x.Stations) })
	s.Reactions, s.Stations = with.shared().Reactions, with.shared().Stations
	s.Discover, s.Shared = with.lists, &ui.Shared{Sync: with.sync, Get: with.shared}
	s.SaveReactions = func(r suggest.Reactions) error { return with.change(func(x *share.Shared) { x.Reactions = r }) }
	s.SaveStations = func(ss []music.Station) error { return with.change(func(x *share.Shared) { x.Stations = ss }) }
	s.Save = func(c config.Config) error {
		if err := alone(c); err != nil {
			return err
		}
		return with.change(func(x *share.Shared) { x.Suggestions = &c.Suggestions })
	}
	return s, nil
}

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
