// Package manager gère le cycle de vie des serveurs Minecraft d'un agent.
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golden0kamia/minager/agent/internal/jars"
	"github.com/golden0kamia/minager/agent/internal/runtime"
	"github.com/golden0kamia/minager/internal/protocol"
)

const (
	consoleLines  = 1000
	stopTimeout   = 60 * time.Second
	statsInterval = 5 * time.Second
)

// Emitter reçoit les événements à relayer au panel.
type Emitter interface {
	Status(protocol.ServerStatus)
	Stats(protocol.ServerStats)
	Console(protocol.ConsoleLine)
	Backup(protocol.BackupStatus)
}

type nopEmitter struct{}

func (nopEmitter) Status(protocol.ServerStatus) {}
func (nopEmitter) Stats(protocol.ServerStats)   {}
func (nopEmitter) Console(protocol.ConsoleLine) {}
func (nopEmitter) Backup(protocol.BackupStatus) {}

var (
	reDone = regexp.MustCompile(`Done \([0-9.,]+s\)!`) // Paper : « … For help », Velocity : rien
	// Les versions récentes préfixent les messages système (« System chat: »).
	reJoin  = regexp.MustCompile(`\]: (?:System chat: )?([A-Za-z0-9_]{1,16}) joined the game$`)
	reLeave = regexp.MustCompile(`\]: (?:System chat: )?([A-Za-z0-9_]{1,16}) left the game$`)
	reSaved = regexp.MustCompile(`\]: (?:System chat: )?Saved the (?:game|world)$`)
	validID = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)

	// Velocity (log-player-connections) :
	//   [connected player] Bob (/1.2.3.4:5678) has connected
	//   [server connection] Bob -> lobby has connected
	//   [connected player] Bob (/1.2.3.4:5678) has disconnected[: raison]
	reProxyJoin   = regexp.MustCompile(`\]: \[connected player\] ([A-Za-z0-9_]{1,16}) \(.*\) has connected$`)
	reProxyLeave  = regexp.MustCompile(`\]: \[connected player\] ([A-Za-z0-9_]{1,16}) \(.*\) has disconnected(?:: .*)?$`)
	reProxySwitch = regexp.MustCompile(`\]: \[server connection\] ([A-Za-z0-9_]{1,16}) -> ([A-Za-z0-9_-]{1,32}) has connected$`)
)

type server struct {
	spec protocol.ServerSpec
	dir  string

	op sync.Mutex // sérialise les opérations de cycle de vie

	mu           sync.Mutex
	status       string
	message      string
	wantRunning  bool
	console      []string
	followCancel context.CancelFunc
	players      map[string]bool
	playerServer map[string]string // proxy : serveur backend de chaque joueur
	playersKnown bool
	maxPlayers   int
	diskMB       float64
	diskAt       time.Time
	history      []protocol.PlayerEvent // connexions / déconnexions récentes
	saveWait     chan struct{}          // fermé à la ligne « Saved the game »

	startedAt  time.Time // dernier démarrage (remise à zéro des tentatives)
	restarts   int       // redémarrages automatiques consécutifs
	backupOp   string    // "backup" | "restore" | ""
	lastBackup time.Time // plus récente sauvegarde connue
	backupScan bool      // lastBackup initialisé depuis le disque
}

// specCopy renvoie une copie de la spec (modifiable par Update).
func (s *server) specCopy() protocol.ServerSpec {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp := s.spec
	sp.JVMFlags = append([]string(nil), s.spec.JVMFlags...)
	return sp
}

// Manager pilote les serveurs.
type Manager struct {
	rt         runtime.Runtime
	serversDir string
	backupsDir string
	stateFile  string
	log        *slog.Logger

	mu      sync.RWMutex
	servers map[string]*server
	emit    Emitter
}

// New crée un manager ; Load doit être appelé ensuite.
func New(rt runtime.Runtime, dataDir, serversDir string, log *slog.Logger) *Manager {
	return &Manager{
		rt:         rt,
		serversDir: serversDir,
		backupsDir: filepath.Join(dataDir, "backups"),
		stateFile:  filepath.Join(dataDir, "servers.json"),
		log:        log,
		servers:    make(map[string]*server),
		emit:       nopEmitter{},
	}
}

// SetBackupsDir change le dossier des sauvegardes (défaut <data-dir>/backups).
func (m *Manager) SetBackupsDir(dir string) { m.backupsDir = dir }

// SetEmitter branche (ou débranche avec nil) la sortie d'événements.
func (m *Manager) SetEmitter(e Emitter) {
	if e == nil {
		e = nopEmitter{}
	}
	m.mu.Lock()
	m.emit = e
	m.mu.Unlock()
}

func (m *Manager) emitter() Emitter {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.emit
}

// Load relit l'état local et se raccroche aux serveurs déjà en cours.
func (m *Manager) Load(ctx context.Context) error {
	if err := os.MkdirAll(m.serversDir, 0o755); err != nil {
		return err
	}
	b, err := os.ReadFile(m.stateFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var specs []protocol.ServerSpec
	if err := json.Unmarshal(b, &specs); err != nil {
		return fmt.Errorf("%s: %w", m.stateFile, err)
	}
	for _, spec := range specs {
		s := m.newServer(spec)
		m.servers[spec.ID] = s
		st, err := m.rt.State(ctx, spec.ID)
		switch {
		case err != nil:
			s.status, s.message = protocol.StatusError, err.Error()
		case !st.Exists && !fileExists(filepath.Join(s.dir, "server.jar")):
			s.status, s.message = protocol.StatusError, "installation incomplète"
		case st.Running:
			s.status, s.wantRunning = protocol.StatusRunning, true
			m.startFollow(s, runtime.FollowOpts{Tail: 200})
			m.recoverSaveOff(s)
		default:
			s.status = protocol.StatusStopped
		}
	}
	m.log.Info("serveurs chargés", "count", len(specs))
	return nil
}

func (m *Manager) newServer(spec protocol.ServerSpec) *server {
	return &server{spec: spec, dir: filepath.Join(m.serversDir, spec.ID), status: protocol.StatusStopped,
		players: map[string]bool{}, playerServer: map[string]string{}}
}

func (m *Manager) save() error {
	m.mu.RLock()
	list := make([]*server, 0, len(m.servers))
	for _, s := range m.servers {
		list = append(list, s)
	}
	m.mu.RUnlock()
	specs := make([]protocol.ServerSpec, 0, len(list))
	for _, s := range list {
		specs = append(specs, s.specCopy())
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].ID < specs[j].ID })
	b, err := json.MarshalIndent(specs, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.stateFile + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.stateFile)
}

func (m *Manager) get(id string) (*server, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.servers[id]
	if !ok {
		return nil, fmt.Errorf("serveur %s inconnu de cet agent", id)
	}
	return s, nil
}

// Statuses renvoie l'état de tous les serveurs (pour le hello).
func (m *Manager) Statuses() []protocol.ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]protocol.ServerStatus, 0, len(m.servers))
	for id, s := range m.servers {
		s.mu.Lock()
		out = append(out, protocol.ServerStatus{ID: id, Status: s.status, Message: s.message})
		s.mu.Unlock()
	}
	return out
}

func (m *Manager) setStatus(s *server, status, msg string) {
	s.mu.Lock()
	changed := s.status != status || s.message != msg
	s.status, s.message = status, msg
	s.mu.Unlock()
	if changed {
		m.log.Info("statut", "server", s.spec.ID, "status", status, "msg", msg)
		m.emitter().Status(protocol.ServerStatus{ID: s.spec.ID, Status: status, Message: msg})
	}
}

func (m *Manager) consoleLine(s *server, line string) {
	s.mu.Lock()
	s.console = append(s.console, line)
	if len(s.console) > consoleLines {
		s.console = s.console[len(s.console)-consoleLines:]
	}
	proxy := protocol.IsProxy(s.spec.Type)
	if mm := reJoin.FindStringSubmatch(line); !proxy && mm != nil {
		s.players[mm[1]] = true
		s.addHistory(mm[1], true)
	} else if mm := reLeave.FindStringSubmatch(line); !proxy && mm != nil {
		delete(s.players, mm[1])
		s.addHistory(mm[1], false)
	} else if mm := reProxyJoin.FindStringSubmatch(line); proxy && mm != nil {
		s.players[mm[1]] = true
		s.addHistory(mm[1], true)
	} else if mm := reProxyLeave.FindStringSubmatch(line); proxy && mm != nil {
		delete(s.players, mm[1])
		delete(s.playerServer, mm[1])
		s.addHistory(mm[1], false)
	} else if mm := reProxySwitch.FindStringSubmatch(line); proxy && mm != nil {
		s.players[mm[1]] = true
		s.playerServer[mm[1]] = mm[2]
	} else if s.saveWait != nil && reSaved.MatchString(line) {
		close(s.saveWait)
		s.saveWait = nil
	}
	starting := s.status == protocol.StatusStarting
	s.mu.Unlock()
	m.emitter().Console(protocol.ConsoleLine{ID: s.spec.ID, Line: line})
	if starting && reDone.MatchString(line) {
		m.setStatus(s, protocol.StatusRunning, "")
	}
}

// Create installe un nouveau serveur (asynchrone : le statut évolue via événements).
func (m *Manager) Create(spec protocol.ServerSpec) error {
	if !validID.MatchString(spec.ID) {
		return errors.New("identifiant invalide")
	}
	if !protocol.ValidServerType(spec.Type) {
		return fmt.Errorf("type invalide %q", spec.Type)
	}
	if spec.Port <= 0 || spec.Port > 65535 {
		return errors.New("port invalide")
	}
	m.mu.Lock()
	if _, ok := m.servers[spec.ID]; ok {
		m.mu.Unlock()
		return errors.New("serveur déjà existant")
	}
	for _, o := range m.servers {
		if o.spec.Port == spec.Port {
			m.mu.Unlock()
			return fmt.Errorf("port %d déjà utilisé par %s", spec.Port, o.spec.Name)
		}
	}
	s := m.newServer(spec)
	s.status = protocol.StatusInstalling
	m.servers[spec.ID] = s
	m.mu.Unlock()
	if err := m.save(); err != nil {
		return err
	}
	m.emitter().Status(protocol.ServerStatus{ID: spec.ID, Status: protocol.StatusInstalling})
	go m.install(s)
	return nil
}

func (m *Manager) install(s *server) {
	s.op.Lock()
	defer s.op.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	say := func(msg string) { m.consoleLine(s, "[minager] "+msg) }
	fail := func(err error) {
		say("échec de l'installation : " + err.Error())
		m.setStatus(s, protocol.StatusError, err.Error())
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		fail(err)
		return
	}
	say(fmt.Sprintf("Installation de %s %s…", s.spec.Type, s.spec.MCVersion))
	if err := jars.Download(ctx, s.spec.Type, s.spec.MCVersion, s.dir, say); err != nil {
		fail(err)
		return
	}
	if protocol.IsProxy(s.spec.Type) {
		if err := writeDefaultVelocity(s); err != nil {
			fail(err)
			return
		}
	} else {
		if s.spec.AcceptEULA {
			if err := os.WriteFile(filepath.Join(s.dir, "eula.txt"), []byte("# Acceptée via Minager\neula=true\n"), 0o644); err != nil {
				fail(err)
				return
			}
		}
		if err := writeDefaultProperties(s, m.rt.Name() == "process"); err != nil {
			fail(err)
			return
		}
	}
	say("Préparation de l'environnement d'exécution (" + m.rt.Name() + ")…")
	if err := m.rt.Prepare(ctx, s.specCopy(), s.dir); err != nil {
		fail(err)
		return
	}
	say("Installation terminée.")
	m.setStatus(s, protocol.StatusStopped, "")
}

func writeDefaultProperties(s *server, hostPort bool) error {
	p := filepath.Join(s.dir, "server.properties")
	if fileExists(p) {
		return nil
	}
	// Derrière Velocity : online-mode=false (l'authentification est faite par
	// le proxy, forwarding moderne configuré au jalon Velocity). Le port est
	// celui du conteneur ; le port hôte est publié par le runtime.
	port := 25565
	if hostPort { // runtime process : pas de mappage de port
		port = s.spec.Port
	}
	content := "# Généré par Minager\n" +
		"server-port=" + strconv.Itoa(port) + "\n" +
		"online-mode=false\n" +
		"enable-rcon=false\n" +
		"max-players=20\n" +
		"motd=" + strings.ReplaceAll(s.spec.Name, "\n", " ") + "\n"
	return os.WriteFile(p, []byte(content), 0o644)
}

// Start démarre un serveur.
func (m *Manager) Start(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	s.restarts = 0
	s.mu.Unlock()
	return m.start(s)
}

func (m *Manager) start(s *server) error {
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	switch st {
	case protocol.StatusRunning, protocol.StatusStarting:
		return nil
	case protocol.StatusInstalling:
		return errors.New("installation en cours")
	}
	s.mu.Lock()
	restoring := s.backupOp == "restore"
	s.mu.Unlock()
	if restoring {
		return errors.New("restauration en cours")
	}
	if !fileExists(filepath.Join(s.dir, "server.jar")) {
		return errors.New("server.jar absent : installation incomplète")
	}
	maxPlayers := readMaxPlayers(s.dir)
	if protocol.IsProxy(s.spec.Type) {
		n, err := m.prepareVelocity(s)
		if err != nil {
			m.setStatus(s, protocol.StatusError, err.Error())
			return err
		}
		maxPlayers = n
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	s.mu.Lock()
	s.wantRunning = true
	s.players = map[string]bool{}
	s.playerServer = map[string]string{}
	s.playersKnown = true
	s.maxPlayers = maxPlayers
	s.startedAt = time.Now()
	s.mu.Unlock()
	m.setStatus(s, protocol.StatusStarting, "")
	since := time.Now().Add(-2 * time.Second)
	if err := m.rt.Start(ctx, s.specCopy(), s.dir); err != nil {
		s.mu.Lock()
		s.wantRunning = false
		s.mu.Unlock()
		m.setStatus(s, protocol.StatusError, err.Error())
		return err
	}
	m.startFollow(s, runtime.FollowOpts{Since: since})
	return nil
}

// startFollow lance la lecture de la console en tâche de fond.
func (m *Manager) startFollow(s *server, opts runtime.FollowOpts) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.followCancel != nil {
		s.followCancel()
	}
	s.followCancel = cancel
	s.mu.Unlock()
	go func() {
		for first := true; ctx.Err() == nil; first = false {
			o := opts
			if !first {
				o = runtime.FollowOpts{Since: time.Now()}
			}
			err := m.rt.Follow(ctx, s.spec.ID, o, func(l string) { m.consoleLine(s, l) })
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				m.log.Warn("lecture console", "server", s.spec.ID, "err", err)
			}
			st, serr := m.rt.State(ctx, s.spec.ID)
			if serr == nil && !st.Running {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

func (m *Manager) stopFollow(s *server) {
	s.mu.Lock()
	if s.followCancel != nil {
		s.followCancel()
		s.followCancel = nil
	}
	s.mu.Unlock()
}

// Stop arrête proprement (commande stop, puis kill après délai).
func (m *Manager) Stop(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.op.Lock()
	defer s.op.Unlock()
	return m.stop(s)
}

func (m *Manager) stop(s *server) error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout+30*time.Second)
	defer cancel()
	s.mu.Lock()
	s.wantRunning = false
	s.mu.Unlock()
	st, err := m.rt.State(ctx, s.spec.ID)
	if err != nil {
		return err
	}
	if !st.Running {
		m.stopFollow(s)
		m.setStatus(s, protocol.StatusStopped, "")
		return nil
	}
	m.setStatus(s, protocol.StatusStopping, "")
	stopCmd := "stop"
	if protocol.IsProxy(s.spec.Type) {
		stopCmd = "end" // Velocity : arrêt propre du proxy
	}
	if err := m.rt.SendLine(ctx, s.spec.ID, s.dir, stopCmd); err != nil {
		m.log.Warn("envoi de stop", "server", s.spec.ID, "err", err)
	}
	deadline := time.Now().Add(stopTimeout)
	for time.Now().Before(deadline) {
		st, err = m.rt.State(ctx, s.spec.ID)
		if err == nil && !st.Running {
			break
		}
		time.Sleep(time.Second)
	}
	if st.Running {
		m.consoleLine(s, "[minager] arrêt non terminé après "+stopTimeout.String()+", kill")
		if err := m.rt.Kill(ctx, s.spec.ID); err != nil {
			return err
		}
	}
	m.stopFollow(s)
	m.setStatus(s, protocol.StatusStopped, "")
	return nil
}

// Restart = stop + start.
func (m *Manager) Restart(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.op.Lock()
	defer s.op.Unlock()
	if err := m.stop(s); err != nil {
		return err
	}
	s.mu.Lock()
	s.restarts = 0
	s.mu.Unlock()
	return m.start(s)
}

// Kill arrête immédiatement.
func (m *Manager) Kill(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.wantRunning = false
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := m.rt.Kill(ctx, id); err != nil {
		return err
	}
	m.stopFollow(s)
	m.setStatus(s, protocol.StatusStopped, "tué")
	return nil
}

// Delete arrête et supprime le serveur. Les données sont déplacées dans
// <serversDir>/.deleted/ plutôt que détruites.
func (m *Manager) Delete(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.op.Lock()
	defer s.op.Unlock()
	s.mu.Lock()
	s.wantRunning = false
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = m.rt.Kill(ctx, id)
	m.stopFollow(s)
	if err := m.rt.Remove(ctx, id); err != nil {
		return err
	}
	if fileExists(s.dir) {
		trash := filepath.Join(m.serversDir, ".deleted")
		if err := os.MkdirAll(trash, 0o755); err != nil {
			return err
		}
		if err := os.Rename(s.dir, filepath.Join(trash, id+"-"+time.Now().Format("20060102-150405"))); err != nil {
			return err
		}
	}
	m.mu.Lock()
	delete(m.servers, id)
	m.mu.Unlock()
	return m.save()
}

// Command envoie une commande console.
func (m *Manager) Command(id, cmd string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	cmd = strings.TrimSpace(strings.ReplaceAll(cmd, "\n", " "))
	cmd = strings.TrimPrefix(cmd, "/")
	if cmd == "" {
		return errors.New("commande vide")
	}
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	if st != protocol.StatusRunning && st != protocol.StatusStarting {
		return errors.New("le serveur n'est pas démarré")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	m.consoleLine(s, "> "+cmd)
	return m.rt.SendLine(ctx, id, s.dir, cmd)
}

// Tail renvoie l'historique de console.
func (m *Manager) Tail(id string) ([]string, error) {
	s, err := m.get(id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.console...), nil
}

// Monitor surveille l'état et publie les métriques jusqu'à l'annulation du contexte.
func (m *Manager) Monitor(ctx context.Context) {
	t := time.NewTicker(statsInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		m.mu.RLock()
		list := make([]*server, 0, len(m.servers))
		for _, s := range m.servers {
			list = append(list, s)
		}
		m.mu.RUnlock()
		for _, s := range list {
			m.check(ctx, s)
			m.scheduleBackup(s)
		}
	}
}

func (m *Manager) check(ctx context.Context, s *server) {
	s.mu.Lock()
	status, want := s.status, s.wantRunning
	s.mu.Unlock()
	if status != protocol.StatusStarting && status != protocol.StatusRunning {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := m.rt.State(cctx, s.spec.ID)
	if err != nil {
		m.log.Warn("état", "server", s.spec.ID, "err", err)
		return
	}
	if !st.Running {
		// arrêt non demandé = crash
		if want {
			s.mu.Lock()
			s.wantRunning = false
			s.mu.Unlock()
			msg := "arrêt inattendu (code " + strconv.Itoa(st.ExitCode) + ")"
			m.consoleLine(s, "[minager] "+msg)
			m.stopFollow(s)
			m.crashed(s, msg)
			return
		}
		m.setStatus(s, protocol.StatusStopped, "")
		m.stopFollow(s)
		return
	}
	rs, err := m.rt.Stats(cctx, s.spec.ID)
	if err != nil {
		return
	}
	s.mu.Lock()
	if time.Since(s.diskAt) > time.Minute {
		s.diskMB, s.diskAt = dirSizeMB(s.dir), time.Now()
	}
	limit := float64(rs.MemLimit) / 1048576
	if limit == 0 || limit > 1e9 {
		limit = float64(runtime.MemoryLimitBytes(s.spec.MemoryMB)) / 1048576
	}
	out := protocol.ServerStats{
		ID:           s.spec.ID,
		CPUPercent:   hostCPUPercent(rs.CPUPercent, goruntime.NumCPU()),
		MemUsedMB:    float64(rs.MemUsed) / 1048576,
		MemLimitMB:   limit,
		NetRxBytes:   rs.NetRx,
		NetTxBytes:   rs.NetTx,
		DiskUsedMB:   s.diskMB,
		Players:      len(s.players),
		PlayersMax:   s.maxPlayers,
		PlayersKnown: s.playersKnown,
	}
	s.mu.Unlock()
	m.emitter().Stats(out)
}

// StopAll arrête proprement tous les serveurs (runtime process à l'arrêt de l'agent).
func (m *Manager) StopAll() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.servers))
	for id := range m.servers {
		ids = append(ids, id)
	}
	m.mu.RUnlock()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.Stop(id)
		}()
	}
	wg.Wait()
}

func readMaxPlayers(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		return 20
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "max-players="); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n
			}
		}
	}
	return 20
}

func dirSizeMB(dir string) float64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return float64(total) / 1048576
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// hostCPUPercent ramène un pourcentage « par cœur » (Podman, /proc : 100 % =
// un cœur saturé) à un pourcentage de la machine entière, borné à 0–100, comme
// le CPU de l'hôte.
func hostCPUPercent(perCore float64, ncpu int) float64 {
	if ncpu < 1 {
		ncpu = 1
	}
	v := perCore / float64(ncpu)
	switch {
	case v < 0:
		return 0
	case v > 100:
		return 100
	}
	return v
}
