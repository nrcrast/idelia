package server

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/subsonic"
)

const (
	loginTries = 10
	loginPause = 10 * time.Minute
)

// signIn gives a device a key for the login of the music server's user.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var q api.Login
	if !read(w, r, mostOther, &q) {
		return
	}
	forgive, ok := s.try()
	if !ok {
		s.log.Print("a device wasn't signed in: too many tries")
		fail(w, http.StatusTooManyRequests, errors.New("there were too many wrong logins; use a code, or try again in ten minutes"))
		return
	}
	err := s.o.Keeper.SignIn(r.Context(), q)
	if !errors.Is(err, subsonic.ErrRefused) {
		forgive() // it doesn't count
	}
	name := nameOf(q.Name)
	var d device
	if err == nil {
		d, err = s.devs.signIn(name)
	}
	if err != nil {
		s.log.Print("a device wasn't signed in: ", err)
		fail(w, http.StatusForbidden, err)
		return
	}
	s.log.Printf("%q is signed in", name)
	answer(w, api.Joined{Key: d.Key}, nil)
}

// try counts a login as wrong before it is known, so that many at once don't
// get more tries. forgive takes that back.
func (s *Server) try() (forgive func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.o.Now()
	s.wrong = slices.DeleteFunc(s.wrong, func(t time.Time) bool { return now.Sub(t) >= loginPause })
	if len(s.wrong) >= loginTries {
		return nil, false
	}
	s.wrong = append(s.wrong, now)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if i := slices.Index(s.wrong, now); i >= 0 {
			s.wrong = slices.Delete(s.wrong, i, i+1)
		}
	}, true
}
