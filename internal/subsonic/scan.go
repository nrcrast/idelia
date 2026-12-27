package subsonic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

const (
	scanEvery = time.Second // between questions whether it is done
	scanStart = 5           // so many answers may come before it starts
)

// scanJSON is how a server's search for new files goes. Only Navidrome says
// when the last one ended and what went wrong.
type scanJSON struct {
	Scanning bool   `json:"scanning"`
	LastScan string `json:"lastScan"`
	Error    string `json:"error"`
	Count    int    `json:"count"`
}

// LastScan returns something that differs after each scan, or "" while one
// runs.
func (c *Client) LastScan(ctx context.Context) (string, error) {
	r, err := c.get(ctx, "getScanStatus", nil)
	switch {
	case err != nil || r.Scan.Scanning:
		return "", err
	case r.Scan.LastScan == "": // the number of files is better than nothing
		return fmt.Sprint(r.Scan.Count, " files"), nil
	}
	return r.Scan.LastScan, nil
}

// Scan makes the server look for new and changed files, and returns when it is
// done.
func (c *Client) Scan(ctx context.Context) error {
	r, err := c.get(ctx, "getScanStatus", nil)
	if err != nil {
		return err
	}
	before := r.Scan.LastScan
	if r, err = c.post(ctx, "startScan", nil); err != nil {
		return err
	}
	seen, failures := r.Scan.Scanning, 0
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(scanEvery):
		}
		r, err := c.get(ctx, "getScanStatus", nil)
		if err != nil {
			if failures++; failures == 3 { // it may be busy
				return err
			}
			continue
		}
		failures = 0
		if r.Scan.Scanning {
			seen = true
			continue
		}
		if seen || r.Scan.LastScan != before || i >= scanStart {
			if r.Scan.Error != "" {
				return errors.New("the server said: " + music.Printable(r.Scan.Error))
			}
			return nil
		}
	}
}
