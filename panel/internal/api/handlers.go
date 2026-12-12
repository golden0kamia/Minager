package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/golden0kamia/minager/internal/enrolltoken"
	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/auth"
	"github.com/golden0kamia/minager/panel/internal/hub"
	"github.com/golden0kamia/minager/panel/internal/store"
)

// ---------- Authentification ----------

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.allow(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de tentatives, réessayer dans quelques minutes"})
		return
	}
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	u, err := a.Store.UserByName(r.Context(), strings.TrimSpace(in.Username))
	if err != nil && err != store.ErrNotFound {
		a.fail(w, r, err)
		return
	}
	if err == store.ErrNotFound {
		// coût constant pour ne pas révéler l'existence du compte
		_ = auth.VerifyPassword(in.Password, dummyHash)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "identifiants invalides"})
		return
	}
	if !auth.VerifyPassword(in.Password, u.PasswordHash()) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "identifiants invalides"})
		return
	}
	token, csrf := auth.RandomToken(32), auth.RandomToken(24)
	if err := a.Store.CreateSession(r.Context(), token, u.ID, csrf, sessionTTL); err != nil {
		a.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: a.Cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "csrf": csrf})
}

var dummyHash, _ = auth.HashPassword("minager-dummy-password")

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = a.Store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: a.Cfg.SecureCookies, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	csrf, _ := r.Context().Value(keyCSRF).(string)
	writeJSON(w, http.StatusOK, map[string]any{"user": userFrom(r.Context()), "csrf": csrf})
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	u, err := a.Store.UserByID(r.Context(), userFrom(r.Context()).ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !auth.VerifyPassword(in.Current, u.PasswordHash()) {
		a.fail(w, r, badRequest("mot de passe actuel incorrect"))
		return
	}
	if err := auth.ValidatePassword(in.New); err != nil {
		a.fail(w, r, badRequest("%v", err))
		return
	}
	hash, err := auth.HashPassword(in.New)
	if err == nil {
		err = a.Store.UpdateUser(r.Context(), u.ID, "", hash) // invalide toutes les sessions
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- WebSocket navigateur ----------

func (a *API) ws(w http.ResponseWriter, r *http.Request) {
	opts := &websocket.AcceptOptions{}
	for _, o := range a.Cfg.AllowedOrigins {
		if i := strings.Index(o, "://"); i >= 0 {
			opts.OriginPatterns = append(opts.OriginPatterns, o[i+3:])
		}
	}
	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		return
	}
	a.Hub.ServeClient(r.Context(), conn)
}

// ---------- Serveurs ----------

type serverView struct {
	store.Server
	AgentName string   `json:"agent_name"`
	Live      hub.Live `json:"live"`
}

func (a *API) agentNames(ctx context.Context) (map[string]string, error) {
	agents, err := a.Store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(agents))
	for _, ag := range agents {
		m[ag.ID] = ag.Name
	}
	return m, nil
}

func (a *API) listServers(w http.ResponseWriter, r *http.Request) {
	servers, err := a.Store.ListServers(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	names, err := a.agentNames(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]serverView, 0, len(servers))
	for _, s := range servers {
		out = append(out, serverView{Server: s, AgentName: names[s.AgentID], Live: a.Hub.LiveOf(s.ID)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getServer(w http.ResponseWriter, r *http.Request) {
	s, err := a.Store.GetServer(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	ag, err := a.Store.GetAgent(r.Context(), s.AgentID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, serverView{Server: s, AgentName: ag.Name, Live: a.Hub.LiveOf(s.ID)})
}

var (
	reVersion = regexp.MustCompile(`^[0-9][0-9A-Za-z.\-]{0,31}$`)
	reImage   = regexp.MustCompile(`^[a-z0-9][a-z0-9./:_@-]{0,254}$`)
	reFlag    = regexp.MustCompile(`^-[A-Za-z0-9:+=._/,-]{1,200}$`)
)

func (a *API) createServer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID    string   `json:"agent_id"`
		Name       string   `json:"name"`
		Type       string   `json:"type"`
		MCVersion  string   `json:"mc_version"`
		MemoryMB   int      `json:"memory_mb"`
		Port       int      `json:"port"`
		JavaImage  string   `json:"java_image"`
		JVMFlags   []string `json:"jvm_flags"`
		AcceptEULA bool     `json:"accept_eula"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "" || len(in.Name) > 48:
		a.fail(w, r, badRequest("nom requis (48 caractères max)"))
		return
	case !protocol.ValidServerType(in.Type):
		a.fail(w, r, badRequest("type invalide"))
		return
	case !reVersion.MatchString(in.MCVersion):
		a.fail(w, r, badRequest("version invalide"))
		return
	case in.MemoryMB < 512 || in.MemoryMB > 262144:
		a.fail(w, r, badRequest("mémoire entre 512 et 262144 Mo"))
		return
	case in.Port < 1024 || in.Port > 65535:
		a.fail(w, r, badRequest("port entre 1024 et 65535"))
		return
	case in.JavaImage != "" && !reImage.MatchString(in.JavaImage):
		a.fail(w, r, badRequest("image Java invalide"))
		return
	case !in.AcceptEULA:
		a.fail(w, r, badRequest("l'EULA Minecraft doit être acceptée"))
		return
	}
	for _, f := range in.JVMFlags {
		if !reFlag.MatchString(f) || strings.HasPrefix(f, "-Xm") || strings.HasPrefix(f, "-jar") {
			a.fail(w, r, badRequest("option JVM refusée : %q", f))
			return
		}
	}
	if _, err := a.Store.GetAgent(r.Context(), in.AgentID); err != nil {
		a.fail(w, r, badRequest("machine inconnue"))
		return
	}
	if !a.Hub.AgentLiveOf(in.AgentID).Online {
		a.fail(w, r, &httpErr{http.StatusServiceUnavailable, "machine hors ligne"})
		return
	}
	srv, err := a.Store.CreateServer(r.Context(), store.Server{
		ID: newID(), AgentID: in.AgentID, Name: in.Name, Type: in.Type, MCVersion: in.MCVersion,
		MemoryMB: in.MemoryMB, Port: in.Port, JavaImage: in.JavaImage, JVMFlags: in.JVMFlags,
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.Hub.RegisterServer(srv.ID, srv.AgentID, protocol.StatusInstalling)
	spec := protocol.ServerSpec{
		ID: srv.ID, Name: srv.Name, Type: srv.Type, MCVersion: srv.MCVersion, MemoryMB: srv.MemoryMB,
		Port: srv.Port, JavaImage: srv.JavaImage, JVMFlags: srv.JVMFlags, AcceptEULA: true,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := a.Hub.CallAgent(ctx, srv.AgentID, protocol.MethodServerCreate, spec, nil); err != nil {
		_ = a.Store.DeleteServer(context.Background(), srv.ID)
		a.Hub.UnregisterServer(srv.ID)
		a.fail(w, r, badRequest("création refusée par la machine : %v", err))
		return
	}
	a.Log.Info("serveur créé", "server", srv.ID, "name", srv.Name, "by", userFrom(r.Context()).Username)
	writeJSON(w, http.StatusCreated, serverView{Server: srv, Live: a.Hub.LiveOf(srv.ID)})
}

func (a *API) deleteServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s, err := a.Store.GetServer(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	force := r.URL.Query().Get("force") == "true"
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	err = a.Hub.CallServer(ctx, id, protocol.MethodServerDelete, protocol.ServerRef{ID: id}, nil)
	if err != nil && !force {
		a.fail(w, r, badRequest("suppression impossible sur la machine : %v (utiliser force pour ne supprimer que l'enregistrement)", err))
		return
	}
	if err := a.Store.DeleteServer(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	a.Hub.UnregisterServer(id)
	a.Log.Info("serveur supprimé", "server", id, "name", s.Name, "by", userFrom(r.Context()).Username)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) serverAction(w http.ResponseWriter, r *http.Request) {
	id, action := r.PathValue("id"), r.PathValue("action")
	if _, err := a.Store.GetServer(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var err error
	ref := protocol.ServerRef{ID: id}
	switch action {
	case "start":
		err = a.Hub.CallServer(ctx, id, protocol.MethodServerStart, ref, nil)
	case "stop":
		err = a.Hub.CallServer(ctx, id, protocol.MethodServerStop, ref, nil)
	case "restart":
		err = a.Hub.CallServer(ctx, id, protocol.MethodServerRestart, ref, nil)
	case "kill":
		err = a.Hub.CallServer(ctx, id, protocol.MethodServerKill, ref, nil)
	case "command":
		var in struct {
			Command string `json:"command"`
		}
		if err := readJSON(r, &in); err != nil {
			a.fail(w, r, err)
			return
		}
		if len(in.Command) > 1000 {
			a.fail(w, r, badRequest("commande trop longue"))
			return
		}
		err = a.Hub.CallServer(ctx, id, protocol.MethodServerCommand, protocol.CommandParams{ID: id, Command: in.Command}, nil)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "action inconnue"})
		return
	}
	if err != nil {
		if !errors.Is(err, hub.ErrAgentOffline) && !errors.Is(err, context.DeadlineExceeded) {
			err = &httpErr{http.StatusConflict, err.Error()} // refus de l'agent (ex. serveur arrêté)
		}
		a.fail(w, r, err)
		return
	}
	a.Log.Info("action serveur", "server", id, "action", action, "by", userFrom(r.Context()).Username)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listVersions(w http.ResponseWriter, r *http.Request) {
	list, err := a.Versions.List(r.Context(), r.PathValue("type"))
	if err != nil {
		a.fail(w, r, &httpErr{http.StatusBadGateway, "liste des versions indisponible : " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---------- Agents (machines) ----------

type agentView struct {
	store.Agent
	Live any `json:"live"`
}

func (a *API) listAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := a.Store.ListAgents(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]agentView, 0, len(agents))
	for _, ag := range agents {
		out = append(out, agentView{Agent: ag, Live: a.Hub.AgentLiveOf(ag.ID)})
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) enrollToken(secret string) string {
	return enrolltoken.Token{URL: a.Cfg.AgentURL, CAFingerprint: a.CA.Fingerprint(), Secret: secret}.Encode()
}

func (a *API) createAgent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 48 {
		a.fail(w, r, badRequest("nom requis (48 caractères max)"))
		return
	}
	id, secret := newID(), auth.RandomToken(32)
	if err := a.Store.CreateAgentWithToken(r.Context(), id, in.Name, secret, enrollTTL); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "token": a.enrollToken(secret), "expires_in_hours": int(enrollTTL.Hours())})
}

func (a *API) agentToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := a.Store.GetAgent(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	secret := auth.RandomToken(32)
	if err := a.Store.NewEnrollToken(r.Context(), id, secret, enrollTTL); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "token": a.enrollToken(secret), "expires_in_hours": int(enrollTTL.Hours())})
}

func (a *API) deleteAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.Store.DeleteAgent(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	a.Hub.Disconnect(id)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Utilisateurs ----------

func (a *API) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.Store.ListUsers(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

var reUsername = regexp.MustCompile(`^[A-Za-z0-9_.-]{2,32}$`)

func (a *API) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	if !reUsername.MatchString(in.Username) {
		a.fail(w, r, badRequest("nom d'utilisateur : 2 à 32 caractères parmi lettres, chiffres, _ . -"))
		return
	}
	if !auth.ValidRole(in.Role) {
		a.fail(w, r, badRequest("rôle invalide"))
		return
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		a.fail(w, r, badRequest("%v", err))
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	u, err := a.Store.CreateUser(r.Context(), in.Username, hash, in.Role)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (a *API) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.fail(w, r, badRequest("id invalide"))
		return
	}
	var in struct {
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	if in.Role != "" && !auth.ValidRole(in.Role) {
		a.fail(w, r, badRequest("rôle invalide"))
		return
	}
	var hash string
	if in.Password != "" {
		if err := auth.ValidatePassword(in.Password); err != nil {
			a.fail(w, r, badRequest("%v", err))
			return
		}
		if hash, err = auth.HashPassword(in.Password); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	if err := a.Store.UpdateUser(r.Context(), id, in.Role, hash); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		a.fail(w, r, badRequest("id invalide"))
		return
	}
	if id == userFrom(r.Context()).ID {
		a.fail(w, r, badRequest("impossible de supprimer son propre compte"))
		return
	}
	if err := a.Store.DeleteUser(r.Context(), id); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
