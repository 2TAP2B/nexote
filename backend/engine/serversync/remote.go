package serversync

import (
	"errors"
	"io"
	"net/http"
	"strings"
)

// The page manages accounts and space members on the paired server
// through the engine (the device token never leaves it):
//
//	ANY /api/local/remote/{path...} → <server>/api/sync/remote/{path...}
//
// Method, query, JSON body and the server's answer pass through as they
// are; the server decides what the paired account may do. A 401 (the token
// was revoked) becomes 409 with a message, because the page treats any 401
// as a lost session.

var (
	errRemoteUnpaired = errors.New("This device isn't paired with a server. Pair it in Settings › Server to manage people.")
	errRemoteRevoked  = errors.New("The server no longer accepts this device. Pair it again in Settings › Server.")
)

func (s *Service) handleRemote(w http.ResponseWriter, r *http.Request) {
	c, err := s.current()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if c == nil {
		writeError(w, http.StatusConflict, errRemoteUnpaired)
		return
	}
	if c.Revoked {
		writeError(w, http.StatusConflict, errRemoteRevoked)
		return
	}
	server, err := ParseServer(c.Server)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	path := r.PathValue("path")
	if path == "" || strings.Contains(path, "..") {
		writeError(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	target := server.String() + "/api/sync/remote/" + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	var body io.Reader
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		body = http.MaxBytesReader(w, r.Body, maxBody)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && body != nil {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("Accept", r.Header.Get("Accept"))
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := s.httpClient().Do(req)
	if err != nil {
		// Offline or the server is down.
		writeError(w, http.StatusServiceUnavailable, describeError(server, err))
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		s.update(c.Token, func(next *credentials) { next.Revoked = true })
		writeError(w, http.StatusConflict, errRemoteRevoked)
		return
	}
	for _, h := range []string{"Content-Type", "Cache-Control", "Content-Length"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(res.Body, maxBody))
}
