package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//go:embed web/*
var assets embed.FS

type session struct {
	csrf    string
	expires time.Time
	signed  bool
}
type app struct {
	readOnly         bool
	remote           map[string]manifest
	active           *operation
	root, self, user string
	hash             []byte
	secure           bool
	timeout          time.Duration
	busy, mu         sync.Mutex
	sessions         map[string]session
	retry            map[string]time.Time
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "proxy-helper" {
		check(serveProxy())
		return
	}
	a := &app{user: os.Getenv("AUTH_USER"), self: os.Getenv("SELF_STACK_NAME"), sessions: map[string]session{}, retry: map[string]time.Time{}}
	if strings.TrimSpace(a.user) == "" {
		log.Fatal("AUTH_USER required")
	}
	var err error
	a.root, err = canonical(os.Getenv("STACKS_DIR"))
	check(err)
	a.readOnly, err = strconv.ParseBool(env("READ_ONLY", "false"))
	check(err)
	a.secure, err = strconv.ParseBool(env("SESSION_SECURE", "false"))
	check(err)
	a.timeout, err = time.ParseDuration(env("COMMAND_TIMEOUT", "15m"))
	check(err)
	if a.timeout <= 0 {
		log.Fatal("COMMAND_TIMEOUT must be positive")
	}
	if h := os.Getenv("AUTH_PASSWORD_HASH"); h != "" {
		a.hash = []byte(h)
		if len(h) != 60 {
			log.Fatal("invalid bcrypt hash")
		}
		_, err = bcrypt.Cost(a.hash)
		check(err)
	} else {
		p := os.Getenv("AUTH_PASSWORD")
		if p == "" {
			log.Fatal("AUTH_PASSWORD_HASH or AUTH_PASSWORD required")
		}
		log.Print("WARNING: plaintext AUTH_PASSWORD configured. Prefer AUTH_PASSWORD_HASH.")
		a.hash, err = bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
		check(err)
	}
	if a.self == "" {
		result := a.capture(context.Background(), "inspect", "--type", "container", "--format", "{{index .Config.Labels \"com.docker.compose.project\"}}", os.Getenv("HOSTNAME"))
		a.self = strings.TrimSpace(result.Output)
		if result.Code != 0 || a.self == "" || a.self == "<no value>" {
			log.Fatalf("Set SELF_STACK_NAME. Container inspection failed (exit %d) %s %s", result.Code, result.Output, result.Error)
		}
	}
	server := http.Server{Addr: env("LISTEN_ADDR", ":8080"), Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Listening on %s, protecting %s", server.Addr, a.self)
	log.Fatal(server.ListenAndServe())
}

func token() string { var b [32]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (a *app) issue(w http.ResponseWriter, old string, signed bool) session {
	ttl := 15 * time.Minute
	if signed {
		ttl = 24 * time.Hour
	}
	id := token()
	s := session{token(), time.Now().Add(ttl), signed}
	a.mu.Lock()
	delete(a.sessions, old)
	for k, v := range a.sessions {
		if time.Now().After(v.expires) {
			delete(a.sessions, k)
		}
	}
	a.sessions[id] = s
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: id, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds())})
	return s
}
func (a *app) validPost(r *http.Request, s session) bool {
	scheme := "http"
	if a.secure || r.TLS != nil {
		scheme = "https"
	}
	for _, key := range []string{"Origin", "Referer"} {
		for _, raw := range r.Header.Values(key) {
			u, err := url.Parse(raw)
			if err != nil || u.Scheme != scheme || u.User != nil || !strings.EqualFold(u.Host, r.Host) {
				return false
			}
		}
	}
	return s.csrf != "" && subtle.ConstantTimeCompare([]byte(s.csrf), []byte(r.PostFormValue("csrf"))) == 1
}
func (a *app) verifyPassword(w http.ResponseWriter, r *http.Request, login bool) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	now := time.Now()
	for k, t := range a.retry {
		if !now.Before(t) {
			delete(a.retry, k)
		}
	}
	if _, ok := a.retry[ip]; ok {
		a.mu.Unlock()
		http.Error(w, "Wait 2 seconds before trying again", 429)
		return false
	}
	a.retry[ip] = now.Add(2 * time.Second)
	a.mu.Unlock()
	pass := r.PostFormValue("password")
	if pass == "" || len(pass) > 72 || bcrypt.CompareHashAndPassword(a.hash, []byte(pass)) != nil || (login && r.PostFormValue("user") != a.user) {
		if login {
			http.Error(w, "Invalid username or password", 401)
		} else {
			http.Error(w, "Incorrect password", 400)
		}
		return false
	}
	a.mu.Lock()
	delete(a.retry, ip)
	a.mu.Unlock()
	return true
}
func (a *app) login(w http.ResponseWriter, r *http.Request, id string) {
	if !a.verifyPassword(w, r, true) {
		return
	}
	a.issue(w, id, true)
	w.WriteHeader(204)
}
func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'")
	limit := int64(8192)
	if r.URL.Path == "/api/compose" {
		limit = 3*maxCompose + 8192
	} else if r.URL.Path == "/api/create" {
		limit = 6*maxCompose + 8192
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	id := ""
	if c, e := r.Cookie("sid"); e == nil {
		id = c.Value
	}
	a.mu.Lock()
	s := a.sessions[id]
	a.mu.Unlock()
	if time.Now().After(s.expires) {
		s = session{}
	}
	route := r.Method + " " + r.URL.Path
	if route == "GET /login" {
		if s.signed {
			http.Redirect(w, r, "/", 303)
			return
		}
		if s.csrf == "" {
			s = a.issue(w, id, false)
		}
		page(w, "login.html", s)
		return
	}
	if r.Method == "POST" && r.ParseForm() != nil {
		http.Error(w, "Invalid or oversized form", 413)
		return
	}
	if r.Method == "POST" && !a.validPost(r, s) {
		http.Error(w, "Invalid request token or origin", 403)
		return
	}
	if route == "POST /login" && !s.signed {
		a.login(w, r, id)
		return
	}
	if !s.signed {
		if route == "GET /" {
			http.Redirect(w, r, "/login", 303)
		} else {
			http.Error(w, "Login required", 401)
		}
		return
	}
	if a.readOnly {
		switch route {
		case "POST /api/create", "POST /api/remove", "POST /api/compose", "POST /api/archive", "POST /api/proxy":
			http.Error(w, "Read-only", 403)
			return
		}
	}
	switch route {
	case "GET /api/external":
		a.external(w, r)
	case "GET /api/operation", "POST /api/cancel":
		a.operationStatus(w, r)
	case "GET /api/archive", "POST /api/archive":
		a.archive(w, r)
	case "GET /api/proxy", "POST /api/proxy":
		a.proxy(w, r)
	case "GET /":
		page(w, "index.html", s, a.readOnly)
	case "GET /convert.js", "GET /app.js", "GET /style.css", "GET /language.js", "GET /terminal.js", "GET /management.js":
		http.FileServer(http.FS(assets)).ServeHTTP(w, withWebPath(r))
	case "POST /logout":
		a.issue(w, id, false)
		w.WriteHeader(204)
	case "GET /api/stacks":
		stacks, err := a.discover(r.Context(), true)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		respond(w, stacks)
	case "GET /api/disk":
		a.disk(r.Context(), w)
	case "GET /api/logs":
		a.logs(w, r, id, s)
	case "POST /api/check":
		a.checkImages(w, r)
	case "POST /api/run":
		a.run(w, r)
	case "POST /api/create":
		a.create(w, r)
	case "POST /api/remove":
		a.removeStack(w, r)
	case "GET /api/compose", "POST /api/compose":
		a.composeFile(w, r)
	default:
		http.NotFound(w, r)
	}
}
func withWebPath(r *http.Request) *http.Request { r.URL.Path = "/web" + r.URL.Path; return r }
func page(w http.ResponseWriter, file string, s session, ro ...bool) {
	data, _ := assets.ReadFile("web/" + file)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := strings.ReplaceAll(string(data), "@readonly@", strconv.FormatBool(len(ro) > 0 && ro[0]))
	fmt.Fprint(w, strings.ReplaceAll(html, "@csrf@", s.csrf))
}
