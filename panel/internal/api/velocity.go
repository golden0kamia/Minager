package api

// Onglet principal Velocity : le proxy est un serveur de type « velocity »
// (cycle de vie, console, fichiers et sauvegardes communs) ; ces routes
// ajoutent la configuration de velocity.toml, les adresses des backends et
// le forwarding moderne sur les serveurs Minecraft.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/store"
)

func (a *API) routesVelocity(mux *http.ServeMux, viewer, admin func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/velocity", viewer(a.getVelocity))
	mux.Handle("GET /api/velocity/config", admin(a.getVelocityConfig))
	mux.Handle("PUT /api/velocity/config", admin(a.putVelocityConfig))
	mux.Handle("POST /api/velocity/forwarding", admin(a.velocityForwarding))
}

// backendView : serveur Minecraft vu depuis le proxy.
type backendView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	MCVersion string `json:"mc_version"`
	AgentName string `json:"agent_name"`
	Port      int    `json:"port"`
	// Nom et adresse suggérés pour velocity.toml.
	ProxyName string `json:"proxy_name"`
	Address   string `json:"address"`
	Status    string `json:"status"`
}

// proxyServer renvoie le proxy Velocity (ErrNotFound s'il n'existe pas).
func (a *API) proxyServer(ctx context.Context) (store.Server, []store.Server, error) {
	servers, err := a.Store.ListServers(ctx)
	if err != nil {
		return store.Server{}, nil, err
	}
	var backends []store.Server
	var proxy *store.Server
	for i, s := range servers {
		if protocol.IsProxy(s.Type) {
			proxy = &servers[i]
		} else {
			backends = append(backends, s)
		}
	}
	if proxy == nil {
		return store.Server{}, backends, store.ErrNotFound
	}
	return *proxy, backends, nil
}

var (
	reSlug  = regexp.MustCompile(`[^a-z0-9_-]+`)
	accents = strings.NewReplacer("à", "a", "â", "a", "ä", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
		"î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ÿ", "y", "œ", "oe", "æ", "ae")
)

// proxyName : nom de serveur valide pour velocity.toml dérivé du nom affiché.
func proxyName(name string, used map[string]bool) string {
	base := strings.Trim(reSlug.ReplaceAllString(accents.Replace(strings.ToLower(name)), "-"), "-")
	if len(base) > 28 {
		base = strings.Trim(base[:28], "-")
	}
	if base == "" || base == "try" {
		base = "serveur"
	}
	n := base
	for i := 2; used[n]; i++ {
		n = base + "-" + strconv.Itoa(i)
	}
	used[n] = true
	return n
}

// backendAddress : adresse du backend vue par le proxy. Les ports sont
// publiés sur l'IP privée de la machine (MINAGER_BIND_ADDR) ; une adresse de
// boucle locale ne vaut que sur la machine du proxy (réseau de l'hôte).
func backendAddress(proxyAgent string, ag store.Agent, port int) string {
	host := ag.BindAddr
	ip := net.ParseIP(host)
	unspecified := host == "" || (ip != nil && ip.IsUnspecified())
	loopback := ip != nil && ip.IsLoopback()
	switch {
	case ag.ID == proxyAgent && (unspecified || loopback):
		host = "127.0.0.1"
	case unspecified || loopback:
		host = ag.Hostname
		if host == "" {
			host = ag.Name
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func (a *API) getVelocity(w http.ResponseWriter, r *http.Request) {
	proxy, backends, err := a.proxyServer(r.Context())
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.fail(w, r, err)
		return
	}
	agents, err2 := a.Store.ListAgents(r.Context())
	if err2 != nil {
		a.fail(w, r, err2)
		return
	}
	byID := make(map[string]store.Agent, len(agents))
	for _, ag := range agents {
		byID[ag.ID] = ag
	}
	out := map[string]any{"server": nil}
	if err == nil {
		out["server"] = serverView{Server: proxy, AgentName: byID[proxy.AgentID].Name, Live: a.Hub.LiveOf(proxy.ID)}
	}
	used := map[string]bool{}
	list := make([]backendView, 0, len(backends))
	for _, s := range backends {
		ag := byID[s.AgentID]
		list = append(list, backendView{
			ID: s.ID, Name: s.Name, Type: s.Type, MCVersion: s.MCVersion, AgentName: ag.Name, Port: s.Port,
			ProxyName: proxyName(s.Name, used), Address: backendAddress(proxy.AgentID, ag, s.Port),
			Status: a.Hub.LiveOf(s.ID).Status,
		})
	}
	out["backends"] = list
	writeJSON(w, http.StatusOK, out)
}

func (a *API) proxyID(r *http.Request) (string, error) {
	proxy, _, err := a.proxyServer(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		return "", &httpErr{http.StatusNotFound, "aucun proxy Velocity"}
	}
	return proxy.ID, err
}

func (a *API) getVelocityConfig(w http.ResponseWriter, r *http.Request) {
	id, err := a.proxyID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var c protocol.VelocityConfig
	if err := a.call(r, id, protocol.MethodVelocityConfigGet, protocol.ServerRef{ID: id}, &c); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) putVelocityConfig(w http.ResponseWriter, r *http.Request) {
	id, err := a.proxyID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var in protocol.VelocityConfig
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	in.ID = id
	var out protocol.VelocityConfig
	if err := a.call(r, id, protocol.MethodVelocityConfigSet, in, &out); err != nil {
		a.fail(w, r, err)
		return
	}
	a.Log.Info("velocity.toml modifié", "server", id, "servers", len(in.Servers), "by", userFrom(r.Context()).Username)
	writeJSON(w, http.StatusOK, out)
}

// forwardingResult : résultat par serveur backend.
type forwardingResult struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	File  string `json:"file,omitempty"`
	Note  string `json:"note,omitempty"`
	Error string `json:"error,omitempty"`
}

// velocityForwarding active (ou désactive) le forwarding moderne de Velocity
// sur les serveurs backend, avec le secret du proxy.
func (a *API) velocityForwarding(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled   bool     `json:"enabled"`
		ServerIDs []string `json:"server_ids"` // vide = tous les serveurs
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	proxy, backends, err := a.proxyServer(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		err = &httpErr{http.StatusNotFound, "aucun proxy Velocity"}
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var sec protocol.VelocitySecret
	var cfg protocol.VelocityConfig
	if err := a.call(r, proxy.ID, protocol.MethodVelocitySecret, protocol.ServerRef{ID: proxy.ID}, &sec); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.call(r, proxy.ID, protocol.MethodVelocityConfigGet, protocol.ServerRef{ID: proxy.ID}, &cfg); err != nil {
		a.fail(w, r, err)
		return
	}
	want := map[string]bool{}
	for _, id := range in.ServerIDs {
		want[id] = true
	}
	results := []forwardingResult{}
	for _, s := range backends {
		if len(want) > 0 && !want[s.ID] {
			continue
		}
		res := forwardingResult{ID: s.ID, Name: s.Name}
		var fr protocol.ForwardingResult
		p := protocol.ForwardingParams{ID: s.ID, Enabled: in.Enabled, Secret: sec.Secret, OnlineMode: cfg.OnlineMode}
		if err := a.call(r, s.ID, protocol.MethodForwardingSet, p, &fr); err != nil {
			res.Error = err.Error()
		} else {
			res.File, res.Note = fr.File, fr.Note
		}
		results = append(results, res)
	}
	a.Log.Info("forwarding Velocity", "enabled", in.Enabled, "servers", len(results), "by", userFrom(r.Context()).Username)
	writeJSON(w, http.StatusOK, results)
}
