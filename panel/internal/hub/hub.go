// Package hub tient l'état temps réel : agents connectés, statut et
// métriques des serveurs, et diffusion vers les navigateurs.
package hub

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/store"
)

// ErrAgentOffline : la machine du serveur n'est pas connectée.
var ErrAgentOffline = errors.New("machine hors ligne")

// Live : état courant d'un serveur.
type Live struct {
	Status    string                `json:"status"`
	Message   string                `json:"message,omitempty"`
	Stats     *protocol.ServerStats `json:"stats,omitempty"`
	UpdatedAt time.Time             `json:"updated_at"`
}

// AgentLive : état courant d'un agent.
type AgentLive struct {
	Online      bool                `json:"online"`
	ConnectedAt *time.Time          `json:"connected_at,omitempty"`
	Host        *protocol.HostStats `json:"host,omitempty"`
}

type agentConn struct {
	id          string
	peer        *protocol.Peer
	connectedAt time.Time
	host        *protocol.HostStats
}

// Hub : état partagé.
type Hub struct {
	store *store.Store
	log   *slog.Logger

	mu          sync.RWMutex
	agents      map[string]*agentConn
	serverAgent map[string]string
	live        map[string]*Live
	clients     map[*Client]struct{}
}

// New crée le hub.
func New(st *store.Store, log *slog.Logger) *Hub {
	return &Hub{
		store:       st,
		log:         log,
		agents:      make(map[string]*agentConn),
		serverAgent: make(map[string]string),
		live:        make(map[string]*Live),
		clients:     make(map[*Client]struct{}),
	}
}

// Load initialise la table serveur → agent.
func (h *Hub) Load(ctx context.Context) error {
	servers, err := h.store.ListServers(ctx)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range servers {
		h.serverAgent[s.ID] = s.AgentID
		h.live[s.ID] = &Live{Status: protocol.StatusUnknown, UpdatedAt: time.Now()}
	}
	return nil
}

// RegisterServer ajoute un serveur créé.
func (h *Hub) RegisterServer(id, agentID, status string) {
	h.mu.Lock()
	h.serverAgent[id] = agentID
	h.live[id] = &Live{Status: status, UpdatedAt: time.Now()}
	h.mu.Unlock()
	h.broadcast(map[string]any{"type": "servers.changed"}, nil)
}

// UnregisterServer retire un serveur supprimé.
func (h *Hub) UnregisterServer(id string) {
	h.mu.Lock()
	delete(h.serverAgent, id)
	delete(h.live, id)
	h.mu.Unlock()
	h.broadcast(map[string]any{"type": "servers.changed"}, nil)
}

// LiveOf renvoie une copie de l'état d'un serveur.
func (h *Hub) LiveOf(id string) Live {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if l, ok := h.live[id]; ok {
		return *l
	}
	return Live{Status: protocol.StatusUnknown}
}

// AgentLiveOf renvoie l'état d'un agent.
func (h *Hub) AgentLiveOf(id string) AgentLive {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.agentLiveLocked(id)
}

func (h *Hub) agentLiveLocked(id string) AgentLive {
	a, ok := h.agents[id]
	if !ok {
		return AgentLive{}
	}
	t := a.connectedAt
	return AgentLive{Online: true, ConnectedAt: &t, Host: a.host}
}

// Snapshot : état complet pour un nouveau client.
func (h *Hub) Snapshot() map[string]any {
	h.mu.RLock()
	defer h.mu.RUnlock()
	servers := make(map[string]Live, len(h.live))
	for id, l := range h.live {
		servers[id] = *l
	}
	agents := make(map[string]AgentLive, len(h.agents))
	for id := range h.agents {
		agents[id] = h.agentLiveLocked(id)
	}
	return map[string]any{"type": "snapshot", "servers": servers, "agents": agents}
}

func (h *Hub) peerFor(serverID string) (*protocol.Peer, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	agentID, ok := h.serverAgent[serverID]
	if !ok {
		return nil, store.ErrNotFound
	}
	a, ok := h.agents[agentID]
	if !ok {
		return nil, ErrAgentOffline
	}
	return a.peer, nil
}

// CallServer envoie une requête à l'agent hébergeant le serveur.
func (h *Hub) CallServer(ctx context.Context, serverID, method string, params, result any) error {
	p, err := h.peerFor(serverID)
	if err != nil {
		return err
	}
	return p.Call(ctx, method, params, result)
}

// CallAgent envoie une requête à un agent.
func (h *Hub) CallAgent(ctx context.Context, agentID, method string, params, result any) error {
	h.mu.RLock()
	a, ok := h.agents[agentID]
	h.mu.RUnlock()
	if !ok {
		return ErrAgentOffline
	}
	return a.peer.Call(ctx, method, params, result)
}

// Disconnect ferme la connexion d'un agent (révocation).
func (h *Hub) Disconnect(agentID string) {
	h.mu.RLock()
	a, ok := h.agents[agentID]
	h.mu.RUnlock()
	if ok {
		a.peer.Close()
	}
}

// ServeAgent gère la connexion d'un agent authentifié ; bloque jusqu'à la fin.
func (h *Hub) ServeAgent(ctx context.Context, agentID string, conn *websocket.Conn) {
	ac := &agentConn{id: agentID, connectedAt: time.Now()}
	ac.peer = protocol.NewPeer(conn, &agentHandler{h: h, id: agentID})

	h.mu.Lock()
	old := h.agents[agentID]
	h.agents[agentID] = ac
	h.mu.Unlock()
	if old != nil {
		h.log.Warn("agent déjà connecté, ancienne connexion fermée", "agent", agentID)
		old.peer.Close()
	}
	h.log.Info("agent connecté", "agent", agentID)
	h.broadcast(map[string]any{"type": "agent.status", "id": agentID, "agent": h.AgentLiveOf(agentID)}, nil)

	err := ac.peer.Run(ctx)

	h.mu.Lock()
	current := h.agents[agentID] == ac
	if current {
		delete(h.agents, agentID)
	}
	var affected []string
	if current {
		for sid, aid := range h.serverAgent {
			if aid == agentID {
				h.live[sid] = &Live{Status: protocol.StatusUnknown, Message: "machine hors ligne", UpdatedAt: time.Now()}
				affected = append(affected, sid)
			}
		}
	}
	h.mu.Unlock()
	if !current {
		return
	}
	h.log.Info("agent déconnecté", "agent", agentID, "err", err)
	_ = h.store.TouchAgent(context.Background(), agentID)
	h.broadcast(map[string]any{"type": "agent.status", "id": agentID, "agent": AgentLive{}}, nil)
	for _, sid := range affected {
		h.broadcast(map[string]any{"type": "server.status", "id": sid, "live": h.LiveOf(sid)}, nil)
	}
}

type agentHandler struct {
	h  *Hub
	id string
}

func (a *agentHandler) HandleRequest(context.Context, string, json.RawMessage) (any, error) {
	return nil, errors.New("le panel n'accepte pas de requêtes des agents")
}

// owns vérifie qu'un agent ne parle que de ses propres serveurs.
func (a *agentHandler) owns(serverID string) bool {
	a.h.mu.RLock()
	defer a.h.mu.RUnlock()
	return a.h.serverAgent[serverID] == a.id
}

func (a *agentHandler) HandleEvent(event string, data json.RawMessage) {
	h := a.h
	switch event {
	case protocol.EventHello:
		var hello protocol.Hello
		if json.Unmarshal(data, &hello) != nil {
			return
		}
		if err := h.store.UpdateAgentHello(context.Background(), store.Agent{
			ID: a.id, Hostname: hello.Hostname, OS: hello.OS, Arch: hello.Arch, CPUs: hello.CPUs,
			MemTotalMB: hello.MemTotalMB, AgentVersion: hello.AgentVersion, Runtime: hello.Runtime,
			BindAddr: hello.BindAddr,
		}); err != nil {
			h.log.Error("hello agent", "agent", a.id, "err", err)
		}
		reported := map[string]bool{}
		for _, s := range hello.Servers {
			reported[s.ID] = true
			a.setStatus(s)
		}
		// serveurs connus du panel mais absents de l'agent
		h.mu.RLock()
		var missing []string
		for sid, aid := range h.serverAgent {
			if aid == a.id && !reported[sid] {
				missing = append(missing, sid)
			}
		}
		h.mu.RUnlock()
		for _, sid := range missing {
			a.setStatus(protocol.ServerStatus{ID: sid, Status: protocol.StatusError, Message: "serveur absent de la machine"})
		}
		go a.syncSpecs()
		h.broadcast(map[string]any{"type": "agent.status", "id": a.id, "agent": h.AgentLiveOf(a.id)}, nil)
	case protocol.EventHostStats:
		var hs protocol.HostStats
		if json.Unmarshal(data, &hs) != nil {
			return
		}
		h.mu.Lock()
		if ac, ok := h.agents[a.id]; ok {
			ac.host = &hs
		}
		h.mu.Unlock()
		h.broadcast(map[string]any{"type": "host.stats", "id": a.id, "host": hs}, nil)
	case protocol.EventServerStatus:
		var s protocol.ServerStatus
		if json.Unmarshal(data, &s) == nil {
			a.setStatus(s)
		}
	case protocol.EventServerStats:
		var s protocol.ServerStats
		if json.Unmarshal(data, &s) != nil || !a.owns(s.ID) {
			return
		}
		h.mu.Lock()
		if l, ok := h.live[s.ID]; ok {
			l.Stats = &s
			l.UpdatedAt = time.Now()
		}
		h.mu.Unlock()
		h.broadcast(map[string]any{"type": "server.stats", "id": s.ID, "stats": s}, nil)
	case protocol.EventBackupStatus:
		var b protocol.BackupStatus
		if json.Unmarshal(data, &b) != nil || !a.owns(b.ID) {
			return
		}
		h.broadcast(map[string]any{"type": "backup.status", "id": b.ID, "backup": b}, nil)
	case protocol.EventConsoleLine:
		var c protocol.ConsoleLine
		if json.Unmarshal(data, &c) != nil || !a.owns(c.ID) {
			return
		}
		h.broadcast(map[string]any{"type": "console.line", "id": c.ID, "line": c.Line}, func(cl *Client) bool {
			return cl.subscribed(c.ID)
		})
	}
}

// syncSpecs renvoie à l'agent la spec de ses serveurs (le panel est la source
// de vérité : paramètres ajoutés depuis la création, agent mis à jour…).
func (a *agentHandler) syncSpecs() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	servers, err := a.h.store.ListServers(ctx)
	if err != nil {
		a.h.log.Warn("synchronisation des serveurs", "agent", a.id, "err", err)
		return
	}
	for _, s := range servers {
		if s.AgentID != a.id {
			continue
		}
		if err := a.h.CallAgent(ctx, a.id, protocol.MethodServerUpdate, s.Spec(), nil); err != nil {
			a.h.log.Debug("synchronisation du serveur", "server", s.ID, "err", err)
		}
	}
}

func (a *agentHandler) setStatus(s protocol.ServerStatus) {
	if !a.owns(s.ID) {
		return
	}
	h := a.h
	h.mu.Lock()
	l, ok := h.live[s.ID]
	if !ok {
		h.mu.Unlock()
		return
	}
	l.Status, l.Message, l.UpdatedAt = s.Status, s.Message, time.Now()
	if s.Status != protocol.StatusRunning && s.Status != protocol.StatusStarting {
		l.Stats = nil
	}
	cp := *l
	h.mu.Unlock()
	h.broadcast(map[string]any{"type": "server.status", "id": s.ID, "live": cp}, nil)
}
