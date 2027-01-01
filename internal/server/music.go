package server

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/config"
	"github.com/nrcrast/idelia/internal/music"
	"github.com/nrcrast/idelia/internal/subsonic"
)

const mostForm = 4 << 20 // a playlist with some ten thousand tracks

// passed are the calls of the Subsonic API that a page may make. The value
// tells whether the answer is a file.
var passed = map[string]bool{
	"ping": false, "getMusicFolders": false, "getAlbumList2": false, "getAlbum": false, "search3": false, "getRandomSongs": false,
	"getArtists": false, "getArtistInfo2": false, "getSong": false, "scrobble": false, "getLyricsBySongId": false,
	"getPlaylists": false, "getPlaylist": false, "createPlaylist": false, "updatePlaylist": false, "deletePlaylist": false,
	"getScanStatus": false, "startScan": false, "stream": true, "getCoverArt": true,
}

// upstream asks music servers. It follows no redirects, as the address has the
// login in it.
var upstream = &http.Client{
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: time.Minute, MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// music passes a call on to a music server, with the login that is kept here.
// The user in it is the name of a library, and the password the device's key.
func (s *Server) music(w http.ResponseWriter, r *http.Request) {
	call := strings.TrimSuffix(r.PathValue("call"), ".view")
	file, ok := passed[call]
	if !ok {
		fail(w, http.StatusNotFound, errors.New("the server doesn't pass this on"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, mostForm)
	if err := r.ParseForm(); err != nil {
		fail(w, http.StatusBadRequest, errors.New("this can't be read"))
		return
	}
	q := r.Form
	d, err := s.devs.signed(q.Get("s"), q.Get("t"))
	if err == nil && d.Plugin {
		err = errUnpair
	}
	if err != nil {
		fail(w, http.StatusUnauthorized, err)
		return
	}
	l, err := s.o.Keeper.Library(q.Get("u"))
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	for _, name := range []string{"u", "p", "t", "s", "apiKey", "jwt", "v", "c", "f"} {
		q.Del(name)
	}
	if l.Type == config.TypePlex {
		s.library(w, r, call, q, l)
		return
	}
	c, err := subsonic.New(l.Name, l.URL, subsonic.Credentials{User: l.User, Salt: l.Salt, Token: l.Token})
	if err != nil {
		fail(w, http.StatusBadGateway, errors.New("the server's library can't be used"))
		return
	}
	ask, err := c.Request(r.Context(), r.Method, call, q)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	s.pass(w, r, ask, l.Name, file)
}

// pass has a music server answer, and passes that on.
func (s *Server) pass(w http.ResponseWriter, r, ask *http.Request, name string, file bool) {
	for _, h := range []string{"Range", "If-Range"} {
		if v := r.Header.Get(h); v != "" {
			ask.Header.Set(h, v)
		}
	}
	a, err := upstream.Do(ask)
	if err != nil {
		if r.Context().Err() == nil {
			var u *url.Error
			if errors.As(err, &u) {
				err = u.Err // without the address
			}
			s.log.Printf("%s doesn't answer: %s", music.Printable(name), music.Printable(err.Error()))
		}
		fail(w, http.StatusBadGateway, errors.New("the music server doesn't answer"))
		return
	}
	defer a.Body.Close()
	if a.StatusCode/100 == 3 && a.StatusCode != http.StatusNotModified {
		fail(w, http.StatusBadGateway, errors.New("the music server's address leads elsewhere"))
		return
	}
	// Whatever else is at the address, a page doesn't get it.
	if kind := a.Header.Get("Content-Type"); !strings.Contains(kind, "json") && (!file || strings.HasPrefix(kind, "text/")) {
		fail(w, http.StatusBadGateway, errors.New("the music server's answer can't be read"))
		return
	}
	for _, name := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := a.Header.Get(name); v != "" {
			w.Header().Set(name, v)
		}
	}
	if file {
		// A track is read as slowly as it is played.
		c := http.NewResponseController(w)
		_, _ = c.SetReadDeadline(time.Time{}), c.SetWriteDeadline(time.Time{})
	}
	w.WriteHeader(a.StatusCode)
	_, _ = io.Copy(w, a.Body)
}
