// Package api exposes the engine and the Smart AI through a token-protected
// HTTP + Server-Sent-Events API bound to the loopback interface, and serves
// the embedded dashboard UI.
//
// Security model: the listener accepts loopback connections only; every
// /api/ request needs the random token published in runtime.json (readable
// by local users, writable by administrators only); the Host header must be
// a loopback name (DNS-rebinding defence) and a present Origin header must
// be the server's own origin (cross-site request defence).
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/ai"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
)

// Options configure the server.
type Options struct {
	Engine      *engine.Engine
	AI          *ai.Assistant
	UI          fs.FS  // embedded web UI (index.html at the root)
	Port        int    // preferred port (0 = appinfo.DefaultAPIPort)
	Mode        string // service | console
	RuntimeFile string // "" = appinfo.RuntimeFile()
}

// Server is the local API server.
type Server struct {
	opt     Options
	e       *engine.Engine
	ai      *ai.Assistant
	token   string
	port    int
	ln      net.Listener
	srv     *http.Server
	ctx     context.Context // server lifetime: background operations
	cancel  context.CancelFunc
	started time.Time

	diagMu   sync.Mutex
	lastDiag *engine.Diagnosis
}

// Runtime is published for the GUI (runtime.json).
type Runtime struct {
	Port    int       `json:"port"`
	Token   string    `json:"token"`
	PID     int       `json:"pid"`
	Version string    `json:"version"`
	Mode    string    `json:"mode"`
	Started time.Time `json:"started"`
}

// URL is the dashboard address.
func (r Runtime) URL() string { return fmt.Sprintf("http://127.0.0.1:%d/", r.Port) }

// ReadRuntime loads runtime.json.
func ReadRuntime(path string) (Runtime, error) {
	if path == "" {
		path = appinfo.RuntimeFile()
	}
	var rt Runtime
	b, err := os.ReadFile(path)
	if err != nil {
		return rt, err
	}
	if err := json.Unmarshal(b, &rt); err != nil {
		return rt, err
	}
	if rt.Port <= 0 || !validToken(rt.Token) {
		return rt, errors.New("invalid runtime.json")
	}
	return rt, nil
}

func validToken(t string) bool {
	if len(t) != 64 {
		return false
	}
	_, err := hex.DecodeString(t)
	return err == nil
}

// NewToken returns a random 256-bit token.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// New creates the server (not yet listening).
func New(opt Options) *Server {
	if opt.Port == 0 {
		opt.Port = appinfo.DefaultAPIPort
	}
	if opt.RuntimeFile == "" {
		opt.RuntimeFile = appinfo.RuntimeFile()
	}
	if opt.Mode == "" {
		opt.Mode = "service"
	}
	s := &Server{opt: opt, e: opt.Engine, ai: opt.AI, started: time.Now()}
	// keep the previous token so open dashboards reconnect after a restart
	if rt, err := ReadRuntime(opt.RuntimeFile); err == nil {
		s.token = rt.Token
	} else {
		s.token = NewToken()
	}
	return s
}

// Listen binds the loopback port (preferred port first, then the next ones,
// then any free port).
func Listen(preferred int) (net.Listener, error) {
	var lastErr error
	for p := preferred; p < preferred+20; p++ {
		ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(p))
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, i18n.Errorf("cannot open the local API port: %v / %w", "tidak dapat membuka port API lokal: %v / %w", lastErr, err)
	}
	return ln, nil
}

// Start listens and serves in the background.
func (s *Server) Start(parent context.Context) error {
	ln, err := Listen(s.opt.Port)
	if err != nil {
		return err
	}
	s.ln = ln
	s.port = ln.Addr().(*net.TCPAddr).Port
	s.ctx, s.cancel = context.WithCancel(parent)
	s.srv = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return s.ctx },
		ErrorLog:          nil,
	}
	rt := Runtime{Port: s.port, Token: s.token, PID: os.Getpid(), Version: appinfo.Version, Mode: s.opt.Mode, Started: s.started}
	if err := store.Save(s.opt.RuntimeFile, rt); err != nil {
		logx.Warnf("api", "writing runtime.json failed: %v", err)
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logx.Errorf("api", "API server stopped: %v", err)
		}
	}()
	logx.Infof("api", "local API listening on http://127.0.0.1:%d/", s.port)
	return nil
}

// Close stops the server.
func (s *Server) Close() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.srv.Shutdown(ctx)
	}
}

// Port returns the bound port.
func (s *Server) Port() int { return s.port }

// Token returns the access token.
func (s *Server) Token() string { return s.token }

// ----------------------------------------------------------------------------
// Middleware

// Handler returns the complete HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	Fallbacks(mux, s.opt.UI)
	return Guard(mux, func() int { return s.port }, func() string { return s.token })
}

// Fallbacks registers the UI for every other GET and a JSON answer for
// unknown API endpoints (GET ones are answered by UIHandler).
func Fallbacks(mux *http.ServeMux, ui fs.FS) {
	mux.Handle("GET /", UIHandler(ui))
	mux.HandleFunc("POST /api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, envelope{Error: i18n.S("unknown endpoint: ", "endpoint tidak dikenal: ") + r.Method + " " + r.URL.Path})
	})
}

// Guard applies the loopback security policy: Host/Origin validation,
// token authentication for /api/ (except /api/ping), security headers and
// panic recovery. port and token are read per request.
func Guard(next http.Handler, port func() int, token func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				logx.Errorf("api", "panic %s %s: %v", r.Method, r.URL.Path, v)
				writeJSON(w, http.StatusInternalServerError, envelope{Error: i18n.S("internal server error", "kesalahan internal server")})
			}
		}()
		p := port()
		if !hostAllowed(r.Host, p) {
			http.Error(w, "host not allowed", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !originAllowed(o, p) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			if r.URL.Path != "/api/ping" && !authorized(r, token()) {
				writeJSON(w, http.StatusUnauthorized, envelope{Error: i18n.S("invalid access token — open the dashboard from the app", "token akses tidak valid — buka dasbor dari aplikasi")})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hostAllowed(host string, port int) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil {
		return false
	}
	if p != strconv.Itoa(port) {
		return false
	}
	switch strings.ToLower(h) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

func originAllowed(origin string, port int) bool {
	for _, h := range []string{"127.0.0.1", "localhost", "[::1]"} {
		if strings.EqualFold(origin, fmt.Sprintf("http://%s:%d", h, port)) {
			return true
		}
	}
	return false
}

func authorized(r *http.Request, token string) bool {
	got := ""
	if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "Bearer ") {
		got = strings.TrimSpace(strings.TrimPrefix(a, "Bearer "))
	} else if t := r.Header.Get("X-Auth-Token"); t != "" {
		got = t
	} else {
		got = r.URL.Query().Get("token")
	}
	return got != "" && token != "" && subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

// ----------------------------------------------------------------------------
// UI

// csp allows only the embedded resources (eSIM operator icons are data URLs).
var uiTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".png":  "image/png",
	".svg":  "image/svg+xml",
	".json": "application/json",
	".ico":  "image/x-icon",
}

const csp = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

// UIHandler serves the embedded single-page UI (unknown paths fall back to
// index.html so client-side routes survive a reload).
func UIHandler(ui fs.FS) http.Handler {
	if ui == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, i18n.S("UI not available", "UI tidak tersedia"), http.StatusNotFound)
		})
	}
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, envelope{Error: i18n.S("unknown endpoint: ", "endpoint tidak dikenal: ") + r.URL.Path})
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(ui, p); err != nil || st.IsDir() {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			p = "index.html"
			r = r2
		}
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasSuffix(p, ".html") {
			w.Header().Set("Content-Security-Policy", csp)
		}
		// explicit types: with nosniff, a wrong mapping in the Windows
		// registry (e.g. .css => text/plain) would stop the UI from loading
		if ct, ok := uiTypes[path.Ext(p)]; ok {
			w.Header().Set("Content-Type", ct)
		}
		files.ServeHTTP(w, r)
	})
}

// ----------------------------------------------------------------------------
// JSON helpers

type envelope struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"` // stable error code for the UI
	Help  any    `json:"help,omitempty"`
}

func pid() int { return os.Getpid() }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// httpError carries an explicit status code.
type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return e.msg }

// badRequest builds a 400 error whose message follows the active UI language.
func badRequest(en, id string, args ...any) error {
	return &httpError{http.StatusBadRequest, i18n.F(en, id, args...)}
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, maxBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return nil // empty body: defaults
		}
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			return &httpError{http.StatusRequestEntityTooLarge, i18n.F("the request is too large (at most %d KB)", "permintaan terlalu besar (maksimal %d KB)", mb.Limit/1024)}
		}
		return badRequest("invalid JSON request: %s", "permintaan JSON tidak valid: %s", jsonProblem(err))
	}
	return nil
}

// maxBody bounds a JSON request body.
const maxBody = 1 << 20

// jsonProblem explains a JSON decoding error in the active language.
func jsonProblem(err error) string {
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		return i18n.F("syntax error at byte %d", "kesalahan sintaks pada byte %d", se.Offset)
	case errors.As(err, &te):
		want := jsonKind(te.Type)
		if te.Field != "" {
			return i18n.F("%q has the wrong type (expected %s)", "%q bertipe salah (seharusnya %s)", te.Field, want)
		}
		return i18n.F("wrong value type (expected %s)", "tipe nilai salah (seharusnya %s)", want)
	case errors.Is(err, io.ErrUnexpectedEOF):
		return i18n.S("the JSON is incomplete", "JSON tidak lengkap")
	}
	return err.Error()
}

// jsonKind names a Go type the way a JSON user thinks of it.
func jsonKind(t reflect.Type) string {
	if t == nil {
		return "?"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "true/false"
	case reflect.String:
		return i18n.S("text", "teks")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return i18n.S("a number", "angka")
	case reflect.Slice, reflect.Array:
		return i18n.S("a list", "daftar")
	case reflect.Map, reflect.Struct:
		return i18n.S("an object", "objek")
	case reflect.Pointer:
		return jsonKind(t.Elem())
	}
	return t.String()
}
