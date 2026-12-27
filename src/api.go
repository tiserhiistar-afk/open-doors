package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"strings"
	"time"
)

// Server answers the page. It sits behind the TOS proxy, which has already
// checked the login; the two platform headers are required here as well.
type Server struct {
	book    *Book
	ask     func()                                // asks the router again and waits for the answer
	outside func(context.Context) (string, error) // finds the public address
	open    bool                                  // development only: no TOS in front
	web     string                                // development only: folder with the page
}

func signedIn(r *http.Request) bool {
	token := r.Header.Get("X-Csrf-Token")
	if token == "" {
		return false
	}
	session, same := false, false
	for _, line := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(line, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
			if !ok {
				continue
			}
			switch k {
			case "TMSESSNAME":
				session = session || v != ""
			case "X-Csrf-Token":
				same = same || v == token
			}
		}
	}
	return session && same
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	// The proxy may hand over the full path or only its end. Both work.
	name := path.Base(path.Clean("/" + r.URL.Path))
	if s.open && s.web != "" && r.Method == http.MethodGet && (r.URL.Path == "/" || strings.Contains(name, ".")) {
		http.FileServer(http.Dir(s.web)).ServeHTTP(w, r)
		return
	}
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Content-Type, X-Csrf-Token, Cookie")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if name == "health" {
		reply(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
		return
	}
	if !s.open && !signedIn(r) {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "sign in"})
		return
	}
	now := time.Now().UnixMilli()
	var body struct {
		Key   string `json:"key"`
		Known bool   `json:"known"`
		Lang  string `json:"lang"`
	}
	if r.Method != http.MethodGet && r.ContentLength != 0 {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "unreadable"})
			return
		}
	}
	switch name + " " + r.Method {
	case "state GET":
	case "router POST":
		s.ask()
	case "door PUT":
		if !s.book.SetKnown(body.Key, body.Known) {
			reply(w, http.StatusNotFound, map[string]string{"error": "no such door"})
			return
		}
	case "settings PUT":
		if s.book.SetSettings(Settings{Lang: body.Lang}) != nil {
			reply(w, http.StatusInternalServerError, map[string]string{"error": "not saved"})
			return
		}
	case "test POST":
		ctx, stop := context.WithTimeout(r.Context(), 5*time.Second)
		address, _ := s.outside(ctx)
		stop()
		if s.book.StartTest(time.Now().UnixMilli(), body.Key, address) == nil {
			reply(w, http.StatusNotFound, map[string]string{"error": "no such door"})
			return
		}
	default:
		reply(w, http.StatusNotFound, map[string]string{"error": "unknown request"})
		return
	}
	reply(w, http.StatusOK, s.book.View(now))
}
