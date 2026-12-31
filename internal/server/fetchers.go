package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/nrcrast/idelia/internal/server/api"
	"github.com/nrcrast/idelia/internal/suggest"
)

// tell has those who wait for news look again.
func (s *Server) tell() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.news)
	s.news = make(chan struct{})
}

// wanted says what is to be fetched. If the fetcher has that already, it waits
// for something else, but not so long that the connection ends.
func (s *Server) wanted(w http.ResponseWriter, r *http.Request, d device) {
	has := r.URL.Query().Get("after")
	enough := time.NewTimer(s.o.Limit * 3 / 8)
	defer enough.Stop()
	for {
		s.mu.Lock()
		news := s.news // before looking, so that none is missed
		s.mu.Unlock()
		if !s.devs.has(d.ID) { // any more
			fail(w, http.StatusUnauthorized, errUnpair)
			return
		}
		x, err := s.o.Keeper.Wanted()
		if err != nil || x.Tag != "" && x.Tag != has {
			answer(w, x, err)
			return
		}
		select {
		case <-news:
			continue
		case <-enough.C:
		case <-s.quit:
		case <-r.Context().Done():
		}
		answer(w, nil, nil)
		return
	}
}

// fetched takes a fetcher's report.
func (s *Server) fetched(w http.ResponseWriter, r *http.Request, d device) {
	var x api.Report
	if !read(w, r, mostNews, &x) {
		return
	}
	if err := suggest.CheckFetched(x.Items); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	err := s.o.Keeper.Fetched(r.Context(), d.ID, x.Items)
	if !s.devs.has(d.ID) { // its access was withdrawn meanwhile
		err = errors.Join(errUnpair, s.o.Keeper.Fetched(r.Context(), d.ID, nil))
	}
	answer(w, nil, err)
}
