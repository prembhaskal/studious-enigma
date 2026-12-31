// Package server serves the web UI and the JSON API on loopback only.
//
// Because any web page the user visits could try to reach 127.0.0.1, API calls are
// protected three ways: the Host header must be loopback (blocks DNS rebinding), the
// request must carry the per-run secret cookie (set only when the launch URL's token is
// presented; SameSite=Strict keeps other sites from sending it), and bodies must be JSON
// (forces a CORS preflight that we never grant).
package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strings"
)

const cookieName = "excaliweb"

func init() {
	// Windows reads MIME types from the registry, where .js is often text/plain,
	// which browsers refuse for module scripts.
	for ext, typ := range map[string]string{
		".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css",
		".html": "text/html; charset=utf-8", ".json": "application/json", ".wasm": "application/wasm",
		".svg": "image/svg+xml", ".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf",
	} {
		_ = mime.AddExtensionType(ext, typ)
	}
}

type Server struct {
	app   *App
	ui    fs.FS
	token string
	port  string // set by SetAddr once the listener is bound
}

func New(app *App, ui fs.FS) *Server {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return &Server{app: app, ui: ui, token: hex.EncodeToString(b)}
}

// LaunchURL is the URL to open in the browser; it carries the secret that starts the session.
func (s *Server) LaunchURL(addr net.Addr) string {
	_, port, _ := net.SplitHostPort(addr.String())
	s.port = port
	return "http://127.0.0.1:" + port + "/?t=" + s.token
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/call", s.handleCall)
	files := http.FileServer(http.FS(s.ui))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" {
			if !s.tokenOK(t) {
				http.Error(w, "bad token", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{
				Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
			http.Redirect(w, r, r.URL.Path, http.StatusFound) // drop the token from the address bar
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return mux
}

func (s *Server) hostOK(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	return host == "127.0.0.1" || host == "localhost" || host == "[::1]" || host == "::1"
}

func (s *Server) tokenOK(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

func (s *Server) handleCall(w http.ResponseWriter, r *http.Request) {
	if !s.hostOK(r) {
		http.Error(w, "bad host", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie(cookieName); err != nil || !s.tokenOK(c.Value) {
		http.Error(w, "missing session; reopen the app from the launch URL", http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20) // diagrams with embedded images get big
	var args call
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Malformed request"})
		return
	}
	cmd := args.str("cmd")
	if cmd == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Malformed request"})
		return
	}
	result, err := s.app.dispatch(cmd, args)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": result})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
