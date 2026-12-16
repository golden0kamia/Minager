package manager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golden0kamia/minager/agent/internal/jars"
	"github.com/golden0kamia/minager/agent/internal/runtime"
	"github.com/golden0kamia/minager/internal/protocol"
)

// fakeRT simule un serveur : au démarrage il écrit le « Done », et la
// commande « stop » l'arrête. crash() simule une sortie inattendue.
type fakeRT struct {
	mu      sync.Mutex
	running map[string]bool
	exit    map[string]int
	lines   map[string]chan string
	sent    []string
}

func newFakeRT() *fakeRT {
	return &fakeRT{running: map[string]bool{}, exit: map[string]int{}, lines: map[string]chan string{}}
}

func (f *fakeRT) Name() string { return "fake" }
func (f *fakeRT) Prepare(context.Context, protocol.ServerSpec, string) error {
	return nil
}
func (f *fakeRT) Start(_ context.Context, s protocol.ServerSpec, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[s.ID] = true
	ch := make(chan string, 100)
	f.lines[s.ID] = ch
	ch <- "[12:00:00 INFO]: Starting minecraft server"
	ch <- "[12:00:05 INFO]: Done (4.321s)! For help, type \"help\""
	return nil
}
func (f *fakeRT) SendLine(_ context.Context, id, _, line string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, line)
	if line == "stop" || line == "end" {
		f.running[id] = false
		close(f.lines[id])
	} else if ch := f.lines[id]; ch != nil {
		ch <- "[12:00:10 INFO]: " + line
		if line == "save-all flush" {
			ch <- "[12:00:11 INFO]: System chat: Saved the game" // format Paper 26
		}
	}
	return nil
}
func (f *fakeRT) crash(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[id] = false
	f.exit[id] = 137
	close(f.lines[id])
}
func (f *fakeRT) Kill(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running[id] = false
	return nil
}
func (f *fakeRT) Remove(context.Context, string) error { return nil }
func (f *fakeRT) State(_ context.Context, id string) (runtime.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return runtime.State{Exists: true, Running: f.running[id], ExitCode: f.exit[id]}, nil
}
func (f *fakeRT) Stats(context.Context, string) (runtime.Stats, error) {
	return runtime.Stats{CPUPercent: 12.5, MemUsed: 512 << 20, MemLimit: 2560 << 20}, nil
}
func (f *fakeRT) Follow(ctx context.Context, id string, _ runtime.FollowOpts, fn func(string)) error {
	f.mu.Lock()
	ch := f.lines[id]
	f.mu.Unlock()
	if ch == nil {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case l, ok := <-ch:
			if !ok {
				return nil
			}
			fn(l)
		}
	}
}

type recorder struct {
	mu       sync.Mutex
	statuses []string
	console  []string
	stats    int
	backups  []protocol.BackupStatus
}

func (r *recorder) Backup(b protocol.BackupStatus) {
	r.mu.Lock()
	r.backups = append(r.backups, b)
	r.mu.Unlock()
}

func (r *recorder) Status(s protocol.ServerStatus) {
	r.mu.Lock()
	r.statuses = append(r.statuses, s.Status)
	r.mu.Unlock()
}
func (r *recorder) Stats(protocol.ServerStats) { r.mu.Lock(); r.stats++; r.mu.Unlock() }
func (r *recorder) Console(c protocol.ConsoleLine) {
	r.mu.Lock()
	r.console = append(r.console, c.Line)
	r.mu.Unlock()
}
func (r *recorder) last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.statuses) == 0 {
		return ""
	}
	return r.statuses[len(r.statuses)-1]
}

func waitStatus(t *testing.T, r *recorder, want string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if r.last() == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t.Fatalf("statut %q attendu, historique %v, console %v", want, r.statuses, r.console)
}

func fakePaperAPI(t *testing.T) {
	jar := []byte("fake jar content")
	sum := sha256.Sum256(jar)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/builds/latest"):
			fmt.Fprintf(w, `{"id":7,"downloads":{"server:default":{"url":"%s/jar","checksums":{"sha256":"%s"}}}}`, srv.URL, hex.EncodeToString(sum[:]))
		case r.URL.Path == "/jar":
			w.Write(jar)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := jars.PaperAPI
	jars.PaperAPI = srv.URL
	t.Cleanup(func() { jars.PaperAPI = old })
}

func TestLifecycle(t *testing.T) {
	fakePaperAPI(t)
	data := t.TempDir()
	rt := newFakeRT()
	m := New(rt, data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	m.SetEmitter(rec)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	spec := protocol.ServerSpec{ID: "srv-1", Name: "Survie", Type: "paper", MCVersion: "1.21.4", MemoryMB: 2048, Port: 25566, AcceptEULA: true}
	if err := m.Create(spec); err != nil {
		t.Fatal(err)
	}
	if err := m.Create(protocol.ServerSpec{ID: "srv-2", Type: "paper", Port: 25566}); err == nil {
		t.Fatal("port dupliqué accepté")
	}
	waitStatus(t, rec, protocol.StatusStopped)

	dir := filepath.Join(data, "servers", "srv-1")
	for _, f := range []string{"server.jar", "eula.txt", "server.properties"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s absent: %v", f, err)
		}
	}
	props, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(props), "online-mode=false") || !strings.Contains(string(props), "server-port=25565") {
		t.Fatalf("server.properties: %s", props)
	}

	// démarrage → running après la ligne « Done »
	if err := m.Start("srv-1"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusRunning)

	if err := m.Command("srv-1", "/say bonjour"); err != nil {
		t.Fatal(err)
	}
	if rt.sent[len(rt.sent)-1] != "say bonjour" {
		t.Fatalf("commande envoyée: %q", rt.sent)
	}

	// métriques publiées par Monitor
	go m.Monitor(ctx)
	m.check(ctx, m.servers["srv-1"])
	rec.mu.Lock()
	if rec.stats == 0 {
		t.Error("aucune métrique publiée")
	}
	rec.mu.Unlock()

	// arrêt propre via la commande stop
	if err := m.Stop("srv-1"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusStopped)
	if rt.sent[len(rt.sent)-1] != "stop" {
		t.Fatalf("stop non envoyé: %q", rt.sent)
	}

	// crash : arrêt non demandé
	if err := m.Start("srv-1"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusRunning)
	rt.crash("srv-1")
	m.check(ctx, m.servers["srv-1"])
	waitStatus(t, rec, protocol.StatusCrashed)

	// persistance : un nouveau manager relit l'état
	m2 := New(rt, data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m2.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := m2.Statuses(); len(st) != 1 || st[0].Status != protocol.StatusStopped {
		t.Fatalf("rechargement: %+v", st)
	}

	// suppression : données déplacées dans .deleted
	if err := m.Delete("srv-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("répertoire encore présent")
	}
	trash, _ := os.ReadDir(filepath.Join(data, "servers", ".deleted"))
	if len(trash) != 1 {
		t.Fatalf("corbeille: %v", trash)
	}
}

func TestInstallBadChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/builds/latest") {
			fmt.Fprintf(w, `{"id":1,"downloads":{"server:default":{"url":"http://%s/jar","checksums":{"sha256":"00"}}}}`, r.Host)
			return
		}
		w.Write([]byte("tampered"))
	}))
	defer srv.Close()
	old := jars.PaperAPI
	jars.PaperAPI = srv.URL
	defer func() { jars.PaperAPI = old }()

	data := t.TempDir()
	m := New(newFakeRT(), data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	_ = m.Load(context.Background())
	rec := &recorder{}
	m.SetEmitter(rec)
	if err := m.Create(protocol.ServerSpec{ID: "x", Name: "x", Type: "paper", MCVersion: "1.21.4", MemoryMB: 1024, Port: 25570, AcceptEULA: true}); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusError)
	if err := m.Start("x"); err == nil {
		t.Fatal("démarrage sans jar accepté")
	}
}

func TestHostCPUPercent(t *testing.T) {
	cases := []struct {
		perCore float64
		ncpu    int
		want    float64
	}{
		{250, 8, 31.25}, // 2,5 cœurs sur 8
		{800, 8, 100},
		{900, 8, 100}, // bruit de mesure : borné
		{50, 1, 50},
		{-1, 4, 0},
		{40, 0, 40},
	}
	for _, c := range cases {
		if got := hostCPUPercent(c.perCore, c.ncpu); got != c.want {
			t.Errorf("hostCPUPercent(%v, %d) = %v, attendu %v", c.perCore, c.ncpu, got, c.want)
		}
	}
}
