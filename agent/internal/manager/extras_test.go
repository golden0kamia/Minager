package manager

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

func newTestManager(t *testing.T, spec protocol.ServerSpec) (*Manager, *fakeRT, *recorder, string) {
	t.Helper()
	fakePaperAPI(t)
	data := t.TempDir()
	rt := newFakeRT()
	m := New(rt, data, filepath.Join(data, "servers"), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	m.SetEmitter(rec)
	if err := m.Create(spec); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusStopped)
	return m, rt, rec, filepath.Join(data, "servers", spec.ID)
}

func baseSpec() protocol.ServerSpec {
	return protocol.ServerSpec{ID: "srv", Name: "Survie", Type: "paper", MCVersion: "1.21.4", MemoryMB: 1024, Port: 25600, AcceptEULA: true}
}

func (f *fakeRT) sentLines() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

func (r *recorder) lastBackup() (protocol.BackupStatus, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.backups) == 0 {
		return protocol.BackupStatus{}, 0
	}
	return r.backups[len(r.backups)-1], len(r.backups)
}

func waitBackupDone(t *testing.T, r *recorder, count int) protocol.BackupStatus {
	t.Helper()
	for i := 0; i < 250; i++ {
		if b, n := r.lastBackup(); n >= count && !b.Running {
			return b
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("opération de sauvegarde non terminée : %+v", r.backups)
	return protocol.BackupStatus{}
}

func TestAutoRestart(t *testing.T) {
	old := restartDelay
	restartDelay = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { restartDelay = old })

	spec := baseSpec()
	spec.AutoRestart, spec.AutoRestartMax = true, 1
	m, rt, rec, _ := newTestManager(t, spec)
	ctx := context.Background()

	if err := m.Start("srv"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusRunning)
	rt.crash("srv")
	m.check(ctx, m.servers["srv"])
	waitStatus(t, rec, protocol.StatusRunning) // redémarré automatiquement

	rt.crash("srv")
	m.check(ctx, m.servers["srv"])
	waitStatus(t, rec, protocol.StatusCrashed)
	time.Sleep(50 * time.Millisecond)
	if st := m.Statuses()[0]; st.Status != protocol.StatusCrashed || !strings.Contains(st.Message, "abandonné") {
		t.Fatalf("abandon attendu : %+v", st)
	}
}

func TestSettingsPlayersBackups(t *testing.T) {
	m, rt, rec, dir := newTestManager(t, baseSpec())

	// paramètres
	spec := baseSpec()
	spec.MemoryMB, spec.BackupKeep, spec.JVMFlags = 3072, 2, []string{"-XX:+UseG1GC"}
	if err := m.Update(spec); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(dir)), "servers.json"))
	if !strings.Contains(string(b), `"memory_mb": 3072`) || !strings.Contains(string(b), `"backup_keep": 2`) {
		t.Fatalf("spec non enregistrée : %s", b)
	}
	if err := m.SetProperties("srv", map[string]string{"max-players": "42", "motd": "Salut"}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetProperties("srv", map[string]string{"server-port": "1234"}); err == nil {
		t.Fatal("changement de server-port accepté")
	}
	p, err := m.Properties("srv")
	if err != nil || p.Values["max-players"] != "42" || p.Values["online-mode"] != "false" {
		t.Fatalf("properties : %+v %v", p, err)
	}

	// joueurs : actions refusées serveur arrêté
	if err := m.PlayerAction(protocol.PlayerAction{ID: "srv", Action: protocol.PlayerBan, Target: "Steve"}); err == nil {
		t.Fatal("action acceptée serveur arrêté")
	}
	if err := m.Start("srv"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, rec, protocol.StatusRunning)
	m.consoleLine(m.servers["srv"], "[12:01:00 INFO]: Steve joined the game")
	m.consoleLine(m.servers["srv"], "[12:01:01 INFO]: System chat: Alex joined the game")
	m.consoleLine(m.servers["srv"], "[12:01:02 INFO]: <Bob> Eve joined the game") // chat : ignoré
	m.consoleLine(m.servers["srv"], "[12:01:03 INFO]: System chat: Alex left the game")
	_ = os.WriteFile(filepath.Join(dir, "whitelist.json"), []byte(`[{"uuid":"u-1","name":"Alex"}]`), 0o644)
	info, err := m.Players("srv")
	if err != nil || len(info.Online) != 1 || info.Online[0] != "Steve" || len(info.History) != 3 || len(info.Whitelist) != 1 {
		t.Fatalf("joueurs : %+v %v", info, err)
	}
	if err := m.PlayerAction(protocol.PlayerAction{ID: "srv", Action: protocol.PlayerBan, Target: "Steve", Reason: "grief\nstop"}); err != nil {
		t.Fatal(err)
	}
	if err := m.PlayerAction(protocol.PlayerAction{ID: "srv", Action: protocol.PlayerKick, Target: "Steve; stop"}); err == nil {
		t.Fatal("pseudo invalide accepté")
	}
	if err := m.PlayerAction(protocol.PlayerAction{ID: "srv", Action: protocol.PlayerBanIP, Target: "not-an-ip"}); err == nil {
		t.Fatal("IP invalide acceptée")
	}
	if sent := rt.sentLines(); sent[len(sent)-1] != "ban Steve grief stop" {
		t.Fatalf("commande : %q", sent)
	}

	// sauvegarde à chaud : save-off / save-all / save-on
	if err := os.WriteFile(filepath.Join(dir, "world.dat"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateBackup("srv", false); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateBackup("srv", false); err == nil {
		t.Fatal("deux sauvegardes simultanées acceptées")
	}
	if st := waitBackupDone(t, rec, 2); st.Error != "" {
		t.Fatalf("sauvegarde : %s", st.Error)
	}
	if _, err := os.Stat(m.saveOffMarker("srv")); !os.IsNotExist(err) {
		t.Fatal("marqueur save-off restant après la sauvegarde")
	}
	sent := strings.Join(rt.sentLines(), ",")
	if !strings.Contains(sent, "save-off,save-all flush,save-on") {
		t.Fatalf("commandes de sauvegarde : %s", sent)
	}
	list, err := m.ListBackups("srv")
	if err != nil || len(list.Backups) != 1 || list.Backups[0].Auto {
		t.Fatalf("liste : %+v %v", list, err)
	}
	name := list.Backups[0].Name
	chunk, err := m.ReadBackup(protocol.BackupReadParams{ID: "srv", Name: name})
	if err != nil || !chunk.EOF || chunk.Size == 0 {
		t.Fatalf("lecture archive : %v", err)
	}
	if _, err := m.ReadBackup(protocol.BackupReadParams{ID: "srv", Name: "../servers.json"}); err == nil {
		t.Fatal("nom de sauvegarde arbitraire accepté")
	}

	// restauration : refusée serveur démarré, puis OK à l'arrêt
	if err := m.RestoreBackup("srv", name); err == nil {
		t.Fatal("restauration acceptée serveur démarré")
	}
	if err := m.Stop("srv"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "world.dat"), []byte("v2"), 0o644)
	if err := m.RestoreBackup("srv", name); err != nil {
		t.Fatal(err)
	}
	if st := waitBackupDone(t, rec, 4); st.Error != "" || st.Op != "restore" {
		t.Fatalf("restauration : %+v", st)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "world.dat")); string(b) != "v1" {
		t.Fatalf("données restaurées : %q", b)
	}
	trash, _ := os.ReadDir(filepath.Join(filepath.Dir(dir), ".deleted"))
	if len(trash) != 1 || !strings.Contains(trash[0].Name(), "avant-restauration") {
		t.Fatalf("anciennes données : %v", trash)
	}

	if err := m.DeleteBackup("srv", name); err != nil {
		t.Fatal(err)
	}
	if list, _ := m.ListBackups("srv"); len(list.Backups) != 0 {
		t.Fatal("sauvegarde non supprimée")
	}
}
