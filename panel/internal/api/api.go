// Package api : API HTTP du panel (navigateur) et points d'entrée agents (mTLS).
package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/golden0kamia/minager/panel/internal/auth"
	"github.com/golden0kamia/minager/panel/internal/hub"
	"github.com/golden0kamia/minager/panel/internal/pki"
	"github.com/golden0kamia/minager/panel/internal/store"
	"github.com/golden0kamia/minager/panel/internal/versions"
)

const (
	sessionCookie = "minager_session"
	sessionTTL    = 7 * 24 * time.Hour
	enrollTTL     = 24 * time.Hour
)

// Config : réglages HTTP.
type Config struct {
	AgentURL       string   // URL publique du point d'entrée agents (dans les jetons)
	SecureCookies  bool     // cookie Secure (panel servi en HTTPS)
	Web            fs.FS    // build statique du front (nil = API seule)
	AllowedOrigins []string // origines supplémentaires (ex. serveur de dev Vite)
}

// API regroupe les dépendances des handlers.
type API struct {
	Store    *store.Store
	Hub      *hub.Hub
	CA       *pki.CA
	Versions *versions.Lister
	Log      *slog.Logger
	Cfg      Config

	limiter loginLimiter
}

type ctxKey int

const (
	keyUser ctxKey = iota
	keyCSRF
)

func userFrom(ctx context.Context) *store.User {
	u, _ := ctx.Value(keyUser).(*store.User)
	return u
}

// ---------- Réponses ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

type httpErr struct {
	status int
	msg    string
}

func (e *httpErr) Error() string { return e.msg }

func badRequest(format string, a ...any) error {
	return &httpErr{http.StatusBadRequest, fmt.Sprintf(format, a...)}
}

func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, msg := http.StatusInternalServerError, "erreur interne"
	var he *httpErr
	switch {
	case errors.As(err, &he):
		status, msg = he.status, he.msg
	case errors.Is(err, store.ErrNotFound):
		status, msg = http.StatusNotFound, "introuvable"
	case errors.Is(err, store.ErrConflict):
		status, msg = http.StatusConflict, err.Error()
	case errors.Is(err, store.ErrForbidden):
		status, msg = http.StatusForbidden, err.Error()
	case errors.Is(err, hub.ErrAgentOffline):
		status, msg = http.StatusServiceUnavailable, err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		status, msg = http.StatusGatewayTimeout, "délai dépassé"
	default:
		a.Log.Error("requête", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return badRequest("JSON invalide: %v", err)
	}
	return nil
}

// ---------- Routage navigateur ----------

// Handler renvoie le routeur HTTP destiné aux navigateurs.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	viewer := func(h http.HandlerFunc) http.Handler { return a.require(auth.RoleViewer, h) }
	mod := func(h http.HandlerFunc) http.Handler { return a.require(auth.RoleModerator, h) }
	admin := func(h http.HandlerFunc) http.Handler { return a.require(auth.RoleAdmin, h) }

	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.Handle("GET /api/auth/me", viewer(a.me))
	mux.Handle("POST /api/auth/password", viewer(a.changePassword))

	mux.Handle("GET /api/ws", viewer(a.ws))

	mux.Handle("GET /api/servers", viewer(a.listServers))
	mux.Handle("POST /api/servers", admin(a.createServer))
	mux.Handle("GET /api/servers/{id}", viewer(a.getServer))
	mux.Handle("DELETE /api/servers/{id}", admin(a.deleteServer))
	mux.Handle("POST /api/servers/{id}/{action}", mod(a.serverAction))
	mux.Handle("GET /api/versions/{type}", viewer(a.listVersions))
	a.routesManage(mux, viewer, mod, admin)
	a.routesVelocity(mux, viewer, admin)

	mux.Handle("GET /api/agents", viewer(a.listAgents))
	mux.Handle("POST /api/agents", admin(a.createAgent))
	mux.Handle("POST /api/agents/{id}/token", admin(a.agentToken))
	mux.Handle("DELETE /api/agents/{id}", admin(a.deleteAgent))

	mux.Handle("GET /api/users", admin(a.listUsers))
	mux.Handle("POST /api/users", admin(a.createUser))
	mux.Handle("PATCH /api/users/{id}", admin(a.updateUser))
	mux.Handle("DELETE /api/users/{id}", admin(a.deleteUser))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "route inconnue"})
	})
	if a.Cfg.Web != nil {
		mux.Handle("/", spaHandler(a.Cfg.Web))
	}
	return securityHeaders(a.session(mux))
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}

// spaHandler sert le build SvelteKit (adapter-static) avec repli sur index.html.
func spaHandler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		st, err := fs.Stat(root, name)
		if err != nil || st.IsDir() && !fsExists(root, path.Join(name, "index.html")) {
			http.ServeFileFS(w, r, root, "index.html")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/_app/immutable/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func fsExists(root fs.FS, name string) bool {
	_, err := fs.Stat(root, name)
	return err == nil
}

// ---------- Session, CSRF, rôles ----------

// session charge l'utilisateur depuis le cookie et vérifie le CSRF des
// requêtes modifiantes (en-tête X-CSRF-Token + contrôle d'Origin).
func (a *API) session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		unsafe := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
		if unsafe && !a.originOK(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origine refusée"})
			return
		}
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			u, csrf, err := a.Store.SessionUser(r.Context(), c.Value, sessionTTL)
			if err == nil {
				if unsafe && r.URL.Path != "/api/auth/login" && r.Header.Get("X-CSRF-Token") != csrf {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "jeton CSRF invalide"})
					return
				}
				ctx := context.WithValue(r.Context(), keyUser, u)
				ctx = context.WithValue(ctx, keyCSRF, csrf)
				r = r.WithContext(ctx)
			} else if !errors.Is(err, store.ErrNotFound) {
				a.fail(w, r, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) originOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // pas un navigateur, ou requête même origine sans en-tête
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	for _, o := range a.Cfg.AllowedOrigins {
		if strings.EqualFold(strings.TrimRight(o, "/"), origin) {
			return true
		}
	}
	return false
}

func (a *API) require(min string, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r.Context())
		if u == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "non authentifié"})
			return
		}
		if !auth.AtLeast(u.Role, min) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "permission insuffisante"})
			return
		}
		h(w, r)
	})
}

// loginLimiter : 10 tentatives par IP et par 5 minutes.
type loginLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	cut := time.Now().Add(-5 * time.Minute)
	h := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= 10 {
		l.hits[ip] = h
		return false
	}
	l.hits[ip] = append(h, time.Now())
	return true
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// newID génère un UUID v4.
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
