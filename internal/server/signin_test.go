package server_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/subsonic"
)

func TestSignIn(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := context.Background()
	try := func(user, password string) (*api.Client, error) {
		c := h.at("")
		return c, c.SignIn(ctx, user, password, "Firefox")
	}
	c, err := try("me", "right")
	if err != nil {
		t.Fatal(err)
	}
	if ds, err := c.Devices(ctx); err != nil || len(ds) != 1 || ds[0].Name != "Firefox" || len(ds[0].May) > 0 {
		t.Errorf("%v %+v", err, ds)
	}
	for range 20 { // that says nothing about the password
		if _, err := try("away", "right"); err == nil || !strings.Contains(err.Error(), "can't reach") {
			t.Fatal(err)
		}
	}

	// Of many at once, ten are tried.
	var wg sync.WaitGroup
	var mu sync.Mutex
	refused := 0
	for range 30 {
		wg.Go(func() {
			_, err := try("me", "guess")
			mu.Lock()
			defer mu.Unlock()
			if errors.Is(err, subsonic.ErrRefused) {
				refused++
			} else if err == nil || !strings.Contains(err.Error(), "too many") {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if refused != 10 {
		t.Errorf("%d were tried", refused)
	}
	if _, err := try("me", "right"); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Error("the right one after ten: ", err)
	}
	if err := h.at("").Pair(ctx, h.code(), "laptop"); err != nil {
		t.Error("a code after ten: ", err)
	}
	h.later(10 * time.Minute)
	if _, err := try("me", "right"); err != nil {
		t.Error("later: ", err)
	}

	x, err := c.NewCode(ctx, api.For{Plugin: true})
	if err != nil || !x.Plugin {
		t.Fatal(x, err)
	}
	if err := h.at("").Pair(ctx, x.Code, "laptop"); err == nil {
		t.Error("a device with a program's code")
	}
	if x, err := c.NewCode(ctx, api.For{}); err != nil || x.Plugin || h.at("").Pair(ctx, x.Code, "laptop") != nil {
		t.Error("a device's code: ", err)
	}
}
