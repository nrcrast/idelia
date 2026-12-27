package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

const (
	// playsEvery is how often plays are sent that couldn't be before.
	playsEvery = time.Minute
	// maxPlays is how many are kept.
	maxPlays = 2000
)

// plays sends what is played to the servers. Plays that can't be sent are
// kept in a file, and sent later with their time.
type plays struct {
	path string
	from *sources

	sending sync.Mutex // so that each is sent once; taken before mu

	mu      sync.Mutex
	pending []*play
}

// play is a track that counts as played.
type play struct {
	Track music.Track
	At    time.Time
	// Tried is set before it is sent. If the answer got lost, it may have
	// been counted.
	Tried bool
}

func newPlays(path string, from *sources) *plays {
	p := &plays{path: path, from: from}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &p.pending) // a damaged file is no reason not to play
	}
	return p
}

// start sends plays from earlier, now and then, until the returned function
// is called.
func (p *plays) start() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for {
			_ = p.send(ctx) // it is tried again
			select {
			case <-ctx.Done():
				return
			case <-time.After(playsEvery):
			}
		}
	}()
	return cancel
}

// report tells a server that a track plays, or that it was played at a time.
// It fails only if that play is lost.
func (p *plays) report(t music.Track, played bool, at time.Time) error {
	if !played {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		sv, id, err := p.from.onServer(ctx, t)
		if sv != nil {
			err = sv.Playing(ctx, id)
		}
		return err
	}
	if p.from.server(t.Library) == nil && len(t.Twins) == 0 {
		return nil // no server has it
	}
	p.mu.Lock()
	p.pending = append(p.pending, &play{Track: t, At: at})
	p.pending = p.pending[max(len(p.pending)-maxPlays, 0):]
	kept := p.save()
	p.mu.Unlock()
	if err := p.send(context.Background()); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.pending) > 0 {
		return kept
	}
	return nil
}

// send sends the plays, the oldest first. Those a server doesn't take are
// dropped, with the last reason returned. Those whose server can't be reached
// stay.
func (p *plays) send(ctx context.Context) error {
	p.sending.Lock()
	defer p.sending.Unlock()
	p.mu.Lock()
	todo := slices.Clone(p.pending)
	p.mu.Unlock()
	var lost error
	down := map[string]bool{} // don't wait for the same server again
	for _, x := range todo {
		if down[x.Track.Library] || ctx.Err() != nil {
			continue
		}
		err := p.one(ctx, x)
		if errors.Is(err, music.ErrUnreachable) || errors.Is(err, music.ErrRefused) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			down[x.Track.Library] = true
			continue
		}
		if err != nil {
			lost = err
		}
		p.mu.Lock()
		p.pending = slices.DeleteFunc(p.pending, func(y *play) bool { return y == x })
		_ = p.save()
		p.mu.Unlock()
	}
	return lost
}

func (p *plays) one(ctx context.Context, x *play) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sv, id, err := p.from.onServer(ctx, x.Track)
	if sv == nil {
		return err
	}
	if x.Tried {
		last, err := sv.LastPlayed(ctx, id)
		if err != nil {
			return err
		}
		if d := last.Sub(x.At); d > -time.Second && d < time.Second {
			return nil // it was counted, and only the answer got lost
		}
	}
	p.mu.Lock()
	x.Tried = true
	_ = p.save()
	p.mu.Unlock()
	return sv.Played(ctx, id, x.At)
}

// save writes the file. p.mu is held.
func (p *plays) save() error {
	if len(p.pending) == 0 {
		if err := os.Remove(p.path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(p.pending)
	if err != nil {
		return err
	}
	return writeFile(p.path, b)
}
