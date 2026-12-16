package manager

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestVelocityProxy(t *testing.T) {
	fakePaperAPI(t)
	data := t.TempDir()
	rt := newFakeRT()
	m := New(rt, data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	m.SetEmitter(rec)

	if err := m.Create(protocol.ServerSpec{ID: "proxy", Name: "Réseau", Type: "velocity", MCVersion: "3.4.0", MemoryMB: 512, Port: 25577}); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusStopped)
	dir := filepath.Join(data, "servers", "proxy")
	for _, f := range []string{"server.jar", "velocity.toml", "forwarding.secret"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s absent : %v", f, err)
		}
	}
	for _, f := range []string{"eula.txt", "server.properties"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s créé pour un proxy", f)
		}
	}
	cfg, err := m.VelocityConfig("proxy")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bind != "0.0.0.0:25577" || cfg.ForwardingMode != protocol.ForwardingModern || !cfg.SecretSet || !strings.Contains(cfg.MOTD, "Réseau") {
		t.Fatalf("config initiale : %+v", cfg)
	}
	sec, err := m.ForwardingSecret("proxy")
	if err != nil || len(sec) != 24 {
		t.Fatalf("secret %q, %v", sec, err)
	}
	if _, err := m.Properties("proxy"); err == nil {
		t.Error("server.properties exposé pour un proxy")
	}

	// bind modifié à la main : rétabli au démarrage
	p := filepath.Join(dir, "velocity.toml")
	b, _ := os.ReadFile(p)
	_ = os.WriteFile(p, []byte(strings.Replace(string(b), "0.0.0.0:25577", "0.0.0.0:1234", 1)), 0o644)

	if err := m.Start("proxy"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusRunning)
	if cfg, _ := m.VelocityConfig("proxy"); cfg.Bind != "0.0.0.0:25577" {
		t.Fatalf("bind non rétabli : %q", cfg.Bind)
	}

	// suivi des joueurs dans les logs de Velocity
	rt.mu.Lock()
	ch := rt.lines["proxy"]
	rt.mu.Unlock()
	ch <- "[12:00:06 INFO]: [connected player] Bob (/1.2.3.4:5555) has connected"
	ch <- "[12:00:06 INFO]: [server connection] Bob -> lobby has connected"
	ch <- "[12:00:07 INFO]: [connected player] Alice (<ip address withheld>) has connected"
	eventually(t, "joueurs non suivis", func() bool {
		pi, _ := m.Players("proxy")
		return len(pi.Online) == 2 && pi.Servers["Bob"] == "lobby"
	})
	ch <- "[12:00:08 INFO]: [connected player] Bob (/1.2.3.4:5555) has disconnected: Kicked"
	eventually(t, "déconnexion non suivie", func() bool {
		pi, _ := m.Players("proxy")
		return slices.Equal(pi.Online, []string{"Alice"}) && pi.Servers["Bob"] == ""
	})

	// configuration : enregistrée puis rechargée à chaud
	cfg.Servers = []protocol.VelocityServer{{Name: "lobby", Address: "10.0.0.10:25566"}}
	cfg.Try = []string{"lobby"}
	cfg.Bind = "0.0.0.0:1" // ignoré : géré par Minager
	out, err := m.SetVelocityConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Reloaded || out.Bind != "0.0.0.0:25577" || len(out.Servers) != 1 {
		t.Fatalf("après enregistrement : %+v", out)
	}
	rt.mu.Lock()
	reloaded := slices.Contains(rt.sent, "velocity reload")
	rt.mu.Unlock()
	if !reloaded {
		t.Error("velocity reload non envoyé")
	}

	// arrêt propre : commande end
	if err := m.Stop("proxy"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusStopped)
	rt.mu.Lock()
	last := rt.sent[len(rt.sent)-1]
	rt.mu.Unlock()
	if last != "end" {
		t.Fatalf("commande d'arrêt : %q", last)
	}

	if _, err := m.SetForwarding(protocol.ForwardingParams{ID: "proxy", Enabled: true, Secret: sec}); err == nil {
		t.Error("forwarding configuré sur le proxy lui-même")
	}
}

func TestSetForwarding(t *testing.T) {
	fakePaperAPI(t)
	data := t.TempDir()
	m := New(newFakeRT(), data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	_ = m.Load(context.Background())
	rec := &recorder{}
	m.SetEmitter(rec)
	if err := m.Create(protocol.ServerSpec{ID: "survie", Name: "Survie", Type: "paper", MCVersion: "1.21.4", MemoryMB: 1024, Port: 25566, AcceptEULA: true}); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusStopped)
	res, err := m.SetForwarding(protocol.ForwardingParams{ID: "survie", Enabled: true, OnlineMode: true, Secret: "abcdefghijkl"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(data, "servers", "survie", res.File))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "    enabled: true\n") || !strings.Contains(string(b), "secret: 'abcdefghijkl'") {
		t.Fatalf("paper-global.yml :\n%s", b)
	}
	if _, err := m.SetForwarding(protocol.ForwardingParams{ID: "survie", Enabled: true, Secret: "court"}); err == nil {
		t.Error("secret trop court accepté")
	}
	if _, err := m.SetForwarding(protocol.ForwardingParams{ID: "survie", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(data, "servers", "survie", res.File))
	if !strings.Contains(string(b), "    enabled: false\n") {
		t.Fatalf("désactivation :\n%s", b)
	}
}
