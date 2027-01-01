package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/share"
)

// A sync that is still under way when the user leaves the server, or quits,
// doesn't bring the copy back.
func TestLateSync(t *testing.T) {
	t.Parallel()
	asked, answer := make(chan bool), make(chan bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- true
		<-answer
		_ = json.NewEncoder(w).Encode(share.Reply{Version: share.Version, Server: "one"})
	}))
	defer srv.Close()
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	o := Options{ConfigPath: in("c.yaml"), QueuePath: in("queue.json"), StationsPath: in("stations.json"), ReactionsPath: in("reactions.json")}
	with := config.Config{Server: config.Server{URL: srv.URL, Key: "k"}}
	for name, leave := range map[string]func(*joined) error{
		"leaves": func(j *joined) error { _, err := o.sharing(config.Config{}, j); return err },
		"quits":  func(j *joined) error { j.leave(); return nil },
	} {
		j := &joined{}
		s, err := o.sharing(with, j)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error)
		go func() { _, err := s.Shared.Sync(context.Background(), false); done <- err }()
		<-asked
		if err := leave(j); err != nil {
			t.Fatal(err)
		}
		answer <- true
		if err := <-done; err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(in("shared.json")); !os.IsNotExist(err) {
			t.Errorf("%s: the copy is there: %v", name, err)
		}
	}
}
