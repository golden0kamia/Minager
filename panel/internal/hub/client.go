package hub

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/golden0kamia/minager/internal/protocol"
)

// Client : un navigateur connecté au WebSocket /api/ws.
type Client struct {
	send chan []byte

	mu       sync.Mutex
	consoles map[string]bool
}

func (c *Client) subscribed(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.consoles[id]
}

// broadcast envoie msg aux clients (filtrés) ; les clients lents perdent des messages.
func (h *Hub) broadcast(msg any, filter func(*Client) bool) {
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if filter != nil && !filter(c) {
			continue
		}
		select {
		case c.send <- b:
		default:
		}
	}
}

type clientMsg struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// ServeClient gère un navigateur ; bloque jusqu'à la déconnexion.
// canSee indique si l'utilisateur peut voir un serveur (toujours vrai au MVP).
func (h *Hub) ServeClient(ctx context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &Client{send: make(chan []byte, 512), consoles: map[string]bool{}}

	snap, _ := json.Marshal(h.Snapshot())
	c.send <- snap
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()

	go func() {
		defer cancel()
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-c.send:
				wctx, wc := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Write(wctx, websocket.MessageText, b)
				wc()
				if err != nil {
					return
				}
			case <-ping.C:
				pctx, pc := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				pc()
				if err != nil {
					return
				}
			}
		}
	}()

	conn.SetReadLimit(64 << 10)
	for {
		var m clientMsg
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			_ = conn.CloseNow()
			return
		}
		switch m.Type {
		case "console.subscribe":
			c.mu.Lock()
			c.consoles[m.ID] = true
			c.mu.Unlock()
			go h.sendHistory(ctx, c, m.ID)
		case "console.unsubscribe":
			c.mu.Lock()
			delete(c.consoles, m.ID)
			c.mu.Unlock()
		}
	}
}

func (h *Hub) sendHistory(ctx context.Context, c *Client, id string) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var res protocol.ConsoleTailResult
	msg := map[string]any{"type": "console.history", "id": id}
	if err := h.CallServer(cctx, id, protocol.MethodConsoleTail, protocol.ServerRef{ID: id}, &res); err != nil {
		msg["error"] = err.Error()
	} else {
		msg["lines"] = res.Lines
	}
	b, _ := json.Marshal(msg)
	select {
	case c.send <- b:
	case <-ctx.Done():
	}
}
