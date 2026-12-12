package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Handler traite les requêtes et événements reçus par un Peer.
type Handler interface {
	HandleRequest(ctx context.Context, method string, params json.RawMessage) (any, error)
	HandleEvent(event string, data json.RawMessage)
}

// ErrClosed est renvoyé quand la connexion est fermée.
var ErrClosed = errors.New("connexion fermée")

// Peer gère une connexion WebSocket bidirectionnelle requête/réponse + événements.
// Utilisé des deux côtés (panel et agent).
type Peer struct {
	conn    *websocket.Conn
	handler Handler

	out    chan Message
	nextID atomic.Uint64

	mu      sync.Mutex
	pending map[string]chan Message
	closed  chan struct{}
	once    sync.Once
}

// NewPeer crée un Peer ; appeler Run pour démarrer les boucles.
func NewPeer(conn *websocket.Conn, h Handler) *Peer {
	conn.SetReadLimit(4 << 20)
	return &Peer{
		conn:    conn,
		handler: h,
		out:     make(chan Message, 256),
		pending: make(map[string]chan Message),
		closed:  make(chan struct{}),
	}
}

// Run bloque jusqu'à la fermeture de la connexion ou l'annulation du contexte.
func (p *Peer) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer p.close()

	errc := make(chan error, 2)
	go func() { errc <- p.writeLoop(ctx) }()
	go func() { errc <- p.readLoop(ctx) }()
	err := <-errc
	cancel()
	_ = p.conn.Close(websocket.StatusNormalClosure, "")
	return err
}

// Done est fermé quand le Peer est terminé.
func (p *Peer) Done() <-chan struct{} { return p.closed }

// Close coupe immédiatement la connexion (Run se termine).
func (p *Peer) Close() { _ = p.conn.CloseNow() }

func (p *Peer) close() {
	p.once.Do(func() {
		close(p.closed)
		p.mu.Lock()
		for id, ch := range p.pending {
			close(ch)
			delete(p.pending, id)
		}
		p.mu.Unlock()
	})
}

func (p *Peer) writeLoop(ctx context.Context) error {
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-p.out:
			wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := wsjson.Write(wctx, p.conn, m)
			cancel()
			if err != nil {
				return err
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := p.conn.Ping(pctx)
			cancel()
			if err != nil {
				return fmt.Errorf("ping: %w", err)
			}
		}
	}
}

func (p *Peer) readLoop(ctx context.Context) error {
	for {
		var m Message
		if err := wsjson.Read(ctx, p.conn, &m); err != nil {
			return err
		}
		switch m.Type {
		case TypeResponse:
			p.mu.Lock()
			ch, ok := p.pending[m.ID]
			delete(p.pending, m.ID)
			p.mu.Unlock()
			if ok {
				ch <- m
			}
		case TypeRequest:
			go p.serve(ctx, m)
		case TypeEvent:
			p.handler.HandleEvent(m.Event, m.Data)
		}
	}
}

func (p *Peer) serve(ctx context.Context, m Message) {
	res := Message{Type: TypeResponse, ID: m.ID}
	result, err := p.handler.HandleRequest(ctx, m.Method, m.Data)
	if err != nil {
		res.Error = err.Error()
	} else if result != nil {
		b, merr := json.Marshal(result)
		if merr != nil {
			res.Error = merr.Error()
		} else {
			res.Data = b
		}
	}
	p.enqueue(res)
}

func (p *Peer) enqueue(m Message) bool {
	select {
	case p.out <- m:
		return true
	case <-p.closed:
		return false
	}
}

// Call envoie une requête et attend la réponse. result peut être nil.
func (p *Peer) Call(ctx context.Context, method string, params, result any) error {
	id := strconv.FormatUint(p.nextID.Add(1), 10)
	m, err := Encode(Message{Type: TypeRequest, ID: id, Method: method}, params)
	if err != nil {
		return err
	}
	ch := make(chan Message, 1)
	p.mu.Lock()
	select {
	case <-p.closed:
		p.mu.Unlock()
		return ErrClosed
	default:
	}
	p.pending[id] = ch
	p.mu.Unlock()

	if !p.enqueue(m) {
		return ErrClosed
	}
	select {
	case <-ctx.Done():
		p.mu.Lock()
		delete(p.pending, id)
		p.mu.Unlock()
		return ctx.Err()
	case res, ok := <-ch:
		if !ok {
			return ErrClosed
		}
		if res.Error != "" {
			return errors.New(res.Error)
		}
		if result != nil && len(res.Data) > 0 {
			return json.Unmarshal(res.Data, result)
		}
		return nil
	}
}

// Notify envoie un événement sans attendre de réponse.
// Les événements sont abandonnés si le tampon d'émission est plein
// (métriques / console : mieux vaut perdre une ligne que bloquer).
func (p *Peer) Notify(event string, data any) error {
	m, err := Encode(Message{Type: TypeEvent, Event: event}, data)
	if err != nil {
		return err
	}
	select {
	case p.out <- m:
		return nil
	case <-p.closed:
		return ErrClosed
	default:
		return errors.New("tampon d'émission plein, événement abandonné")
	}
}

// NotifyWait envoie un événement en attendant de la place (statuts : à ne pas perdre).
func (p *Peer) NotifyWait(event string, data any) error {
	m, err := Encode(Message{Type: TypeEvent, Event: event}, data)
	if err != nil {
		return err
	}
	if !p.enqueue(m) {
		return ErrClosed
	}
	return nil
}
