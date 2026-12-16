// Package link maintient la connexion WebSocket mTLS de l'agent vers le panel.
package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/golden0kamia/minager/agent/internal/hoststats"
	"github.com/golden0kamia/minager/agent/internal/identity"
	"github.com/golden0kamia/minager/agent/internal/manager"
	"github.com/golden0kamia/minager/internal/protocol"
)

// Version de l'agent (remplacée au build via -ldflags).
var Version = "dev"

// Link relie le manager au panel.
type Link struct {
	ID      *identity.Identity
	Manager *manager.Manager
	Host    *hoststats.Collector
	Runtime string
	// BindAddr : IP où les ports Minecraft sont publiés (adresse des
	// backends suggérée au proxy Velocity).
	BindAddr string
	Log      *slog.Logger
}

// Run se connecte et se reconnecte jusqu'à l'annulation du contexte.
func (l *Link) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := l.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		l.Log.Warn("connexion au panel perdue", "err", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (l *Link) session(ctx context.Context) error {
	wsURL := "wss://" + strings.TrimPrefix(l.ID.PanelURL, "https://") + "/api/agent/ws"
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, wsURL, &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: &http.Transport{TLSClientConfig: l.ID.TLS}},
	})
	if err != nil {
		if resp != nil {
			return fmt.Errorf("%s: HTTP %d", wsURL, resp.StatusCode)
		}
		return err
	}
	peer := protocol.NewPeer(conn, &handler{m: l.Manager})
	sctx, scancel := context.WithCancel(ctx)
	defer scancel()

	done := make(chan error, 1)
	go func() { done <- peer.Run(sctx) }()

	host, _ := os.Hostname()
	hello := protocol.Hello{
		ProtocolVersion: protocol.Version,
		AgentVersion:    Version,
		Hostname:        host,
		OS:              goruntime.GOOS,
		Arch:            goruntime.GOARCH,
		CPUs:            goruntime.NumCPU(),
		MemTotalMB:      hoststats.MemTotalMB(),
		Runtime:         l.Runtime,
		BindAddr:        l.BindAddr,
		Servers:         l.Manager.Statuses(),
	}
	if err := peer.NotifyWait(protocol.EventHello, hello); err != nil {
		return err
	}
	l.Manager.SetEmitter(&emitter{p: peer})
	defer l.Manager.SetEmitter(nil)
	l.Log.Info("connecté au panel", "url", l.ID.PanelURL, "agent_id", l.ID.AgentID)

	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-t.C:
			_ = peer.Notify(protocol.EventHostStats, l.Host.Collect())
		}
	}
}

type emitter struct{ p *protocol.Peer }

func (e *emitter) Status(s protocol.ServerStatus) { _ = e.p.NotifyWait(protocol.EventServerStatus, s) }
func (e *emitter) Stats(s protocol.ServerStats)   { _ = e.p.Notify(protocol.EventServerStats, s) }
func (e *emitter) Console(c protocol.ConsoleLine) { _ = e.p.Notify(protocol.EventConsoleLine, c) }
func (e *emitter) Backup(b protocol.BackupStatus) { _ = e.p.NotifyWait(protocol.EventBackupStatus, b) }

type handler struct{ m *manager.Manager }

func (h *handler) HandleEvent(string, json.RawMessage) {}

// decode décode les paramètres d'une requête.
func decode[T any](params json.RawMessage) (T, error) {
	var v T
	err := json.Unmarshal(params, &v)
	return v, err
}

func (h *handler) HandleRequest(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case protocol.MethodServerCreate:
		spec, err := decode[protocol.ServerSpec](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.Create(spec)
	case protocol.MethodServerUpdate:
		spec, err := decode[protocol.ServerSpec](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.Update(spec)
	case protocol.MethodServerCommand:
		p, err := decode[protocol.CommandParams](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.Command(p.ID, p.Command)
	case protocol.MethodFilesList:
		p, err := decode[protocol.FilePath](params)
		if err != nil {
			return nil, err
		}
		return h.m.ListFiles(p.ID, p.Path)
	case protocol.MethodFilesRead:
		p, err := decode[protocol.FileReadParams](params)
		if err != nil {
			return nil, err
		}
		return h.m.ReadFile(p)
	case protocol.MethodFilesWrite:
		p, err := decode[protocol.FileWriteParams](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.WriteFile(p)
	case protocol.MethodFilesMkdir:
		p, err := decode[protocol.FilePath](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.Mkdir(p.ID, p.Path)
	case protocol.MethodFilesDelete:
		p, err := decode[protocol.FilePath](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.DeleteFile(p.ID, p.Path)
	case protocol.MethodFilesRename:
		p, err := decode[protocol.FileRenameParams](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.RenameFile(p.ID, p.From, p.To)
	case protocol.MethodPropertiesSet:
		p, err := decode[protocol.Properties](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.SetProperties(p.ID, p.Values)
	case protocol.MethodPlayersAction:
		p, err := decode[protocol.PlayerAction](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.PlayerAction(p)
	case protocol.MethodBackupRestore:
		p, err := decode[protocol.BackupRef](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.RestoreBackup(p.ID, p.Name)
	case protocol.MethodBackupDelete:
		p, err := decode[protocol.BackupRef](params)
		if err != nil {
			return nil, err
		}
		return nil, h.m.DeleteBackup(p.ID, p.Name)
	case protocol.MethodBackupRead:
		p, err := decode[protocol.BackupReadParams](params)
		if err != nil {
			return nil, err
		}
		return h.m.ReadBackup(p)
	case protocol.MethodVelocityConfigSet:
		p, err := decode[protocol.VelocityConfig](params)
		if err != nil {
			return nil, err
		}
		return h.m.SetVelocityConfig(p)
	case protocol.MethodForwardingSet:
		p, err := decode[protocol.ForwardingParams](params)
		if err != nil {
			return nil, err
		}
		return h.m.SetForwarding(p)
	}
	ref, err := decode[protocol.ServerRef](params)
	if err != nil {
		return nil, err
	}
	// Les opérations longues sont asynchrones : le résultat arrive par les
	// événements de statut.
	async := func(f func(string) error) (any, error) {
		if _, err := h.m.Tail(ref.ID); err != nil {
			return nil, err
		}
		go func() { _ = f(ref.ID) }()
		return nil, nil
	}
	switch method {
	case protocol.MethodServerStart:
		return async(h.m.Start)
	case protocol.MethodServerStop:
		return async(h.m.Stop)
	case protocol.MethodServerRestart:
		return async(h.m.Restart)
	case protocol.MethodServerKill:
		return nil, h.m.Kill(ref.ID)
	case protocol.MethodServerDelete:
		return nil, h.m.Delete(ref.ID)
	case protocol.MethodConsoleTail:
		lines, err := h.m.Tail(ref.ID)
		return protocol.ConsoleTailResult{Lines: lines}, err
	case protocol.MethodPropertiesGet:
		return h.m.Properties(ref.ID)
	case protocol.MethodPlayersGet:
		return h.m.Players(ref.ID)
	case protocol.MethodBackupList:
		return h.m.ListBackups(ref.ID)
	case protocol.MethodBackupCreate:
		return nil, h.m.CreateBackup(ref.ID, false)
	case protocol.MethodVelocityConfigGet:
		return h.m.VelocityConfig(ref.ID)
	case protocol.MethodVelocitySecret:
		sec, err := h.m.ForwardingSecret(ref.ID)
		return protocol.VelocitySecret{Secret: sec}, err
	}
	return nil, errors.New("méthode inconnue: " + method)
}
