package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/golden0kamia/minager/agent/internal/archive"
	"github.com/golden0kamia/minager/agent/internal/files"
	"github.com/golden0kamia/minager/agent/internal/props"
	"github.com/golden0kamia/minager/internal/protocol"
)

const (
	historyLen     = 200
	saveTimeout    = 2 * time.Minute
	stableAfter    = 10 * time.Minute // durée de fonctionnement qui remet les tentatives à zéro
	defaultRetries = 3
)

// restartDelay : attente avant la n-ième tentative de redémarrage automatique
// (10 s, 20 s, 40 s… plafonné à 5 min).
var restartDelay = func(n int) time.Duration {
	d := 10 * time.Second << max(n-1, 0)
	return min(d, 5*time.Minute)
}

var (
	rePlayer     = regexp.MustCompile(`^\.?[A-Za-z0-9_]{1,16}$`)
	reBackupName = regexp.MustCompile(`^(\d{8}-\d{6})(-auto)?\.tar\.zst$`)
)

func (s *server) addHistory(name string, join bool) {
	s.history = append(s.history, protocol.PlayerEvent{Name: name, Join: join, At: time.Now()})
	if len(s.history) > historyLen {
		s.history = s.history[len(s.history)-historyLen:]
	}
}

// ---------- Redémarrage automatique ----------

// crashed publie le crash et programme un redémarrage si la spec le demande.
func (m *Manager) crashed(s *server, msg string) {
	s.mu.Lock()
	auto, limit := s.spec.AutoRestart, s.spec.AutoRestartMax
	if limit <= 0 {
		limit = defaultRetries
	}
	if time.Since(s.startedAt) > stableAfter {
		s.restarts = 0
	}
	n := 0
	if auto {
		s.restarts++
		n = s.restarts
	}
	s.mu.Unlock()
	if !auto {
		m.setStatus(s, protocol.StatusCrashed, msg)
		return
	}
	if n > limit {
		final := fmt.Sprintf("%s — redémarrage automatique abandonné après %d tentatives", msg, limit)
		m.consoleLine(s, "[minager] "+final)
		m.setStatus(s, protocol.StatusCrashed, final)
		return
	}
	d := restartDelay(n)
	m.setStatus(s, protocol.StatusCrashed, fmt.Sprintf("%s — redémarrage automatique %d/%d dans %s", msg, n, limit, d))
	go func() {
		time.Sleep(d)
		s.op.Lock()
		defer s.op.Unlock()
		if cur, err := m.get(s.spec.ID); err != nil || cur != s {
			return // supprimé entre-temps
		}
		s.mu.Lock()
		st := s.status
		s.mu.Unlock()
		if st != protocol.StatusCrashed {
			return // démarré ou arrêté à la main entre-temps
		}
		m.consoleLine(s, fmt.Sprintf("[minager] redémarrage automatique (%d/%d)", n, limit))
		if err := m.start(s); err != nil {
			m.log.Warn("redémarrage automatique", "server", s.spec.ID, "err", err)
		}
	}()
}

// ---------- Paramètres ----------

// Update applique les paramètres modifiables d'un serveur ; mémoire, image
// et options JVM prennent effet au prochain démarrage.
func (m *Manager) Update(spec protocol.ServerSpec) error {
	s, err := m.get(spec.ID)
	if err != nil {
		return err
	}
	if spec.MemoryMB < 512 {
		return errors.New("mémoire invalide")
	}
	s.mu.Lock()
	s.spec.MemoryMB = spec.MemoryMB
	s.spec.JavaImage = spec.JavaImage
	s.spec.JVMFlags = append([]string(nil), spec.JVMFlags...)
	s.spec.AutoRestart = spec.AutoRestart
	s.spec.AutoRestartMax = spec.AutoRestartMax
	s.spec.BackupKeep = spec.BackupKeep
	s.spec.BackupIntervalHours = spec.BackupIntervalHours
	s.mu.Unlock()
	return m.save()
}

// Properties lit server.properties.
func (m *Manager) Properties(id string) (protocol.Properties, error) {
	s, err := m.get(id)
	if err != nil {
		return protocol.Properties{}, err
	}
	if protocol.IsProxy(s.spec.Type) {
		return protocol.Properties{}, errNoProperties
	}
	b, err := os.ReadFile(filepath.Join(s.dir, "server.properties"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return protocol.Properties{}, err
	}
	keys, values := props.Parse(b)
	return protocol.Properties{ID: id, Keys: keys, Values: values}, nil
}

// SetProperties modifie server.properties (pris en compte au redémarrage).
// server-port est géré par Minager (port du conteneur) et ne peut pas changer.
func (m *Manager) SetProperties(id string, values map[string]string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if protocol.IsProxy(s.spec.Type) {
		return errNoProperties
	}
	p := filepath.Join(s.dir, "server.properties")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, cur := props.Parse(b)
	if v, ok := values["server-port"]; ok && v != cur["server-port"] {
		return errors.New("server-port est géré par Minager")
	}
	out, err := props.Update(b, values)
	if err != nil {
		return err
	}
	tmp := p + ".minager-tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// ---------- Fichiers ----------

func (m *Manager) dirOf(id string) (string, error) {
	s, err := m.get(id)
	if err != nil {
		return "", err
	}
	return s.dir, nil
}

// ListFiles liste un dossier du serveur.
func (m *Manager) ListFiles(id, p string) (protocol.FileList, error) {
	dir, err := m.dirOf(id)
	if err != nil {
		return protocol.FileList{}, err
	}
	return files.List(dir, p)
}

// ReadFile lit un bloc de fichier.
func (m *Manager) ReadFile(p protocol.FileReadParams) (protocol.FileChunk, error) {
	dir, err := m.dirOf(p.ID)
	if err != nil {
		return protocol.FileChunk{}, err
	}
	return files.Read(dir, p.Path, p.Offset, p.Limit)
}

// WriteFile écrit un bloc de fichier.
func (m *Manager) WriteFile(p protocol.FileWriteParams) error {
	dir, err := m.dirOf(p.ID)
	if err != nil {
		return err
	}
	return files.Write(dir, p)
}

// Mkdir crée un dossier.
func (m *Manager) Mkdir(id, p string) error {
	dir, err := m.dirOf(id)
	if err != nil {
		return err
	}
	return files.Mkdir(dir, p)
}

// DeleteFile supprime un fichier ou un dossier.
func (m *Manager) DeleteFile(id, p string) error {
	dir, err := m.dirOf(id)
	if err != nil {
		return err
	}
	return files.Delete(dir, p)
}

// RenameFile renomme un fichier ou un dossier.
func (m *Manager) RenameFile(id, from, to string) error {
	dir, err := m.dirOf(id)
	if err != nil {
		return err
	}
	return files.Rename(dir, from, to)
}

// ---------- Joueurs ----------

func readJSONFile(dir, name string, v any) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err == nil {
		_ = json.Unmarshal(b, v)
	}
}

// Players renvoie les joueurs connectés, listes et historique récent.
func (m *Manager) Players(id string) (protocol.PlayersInfo, error) {
	s, err := m.get(id)
	if err != nil {
		return protocol.PlayersInfo{}, err
	}
	out := protocol.PlayersInfo{
		Online: []string{}, Whitelist: []protocol.PlayerEntry{}, Ops: []protocol.PlayerEntry{},
		Banned: []protocol.BanEntry{}, BannedIPs: []protocol.BanEntry{}, History: []protocol.PlayerEvent{},
	}
	s.mu.Lock()
	out.Running = s.status == protocol.StatusRunning
	if out.Running {
		for name := range s.players {
			out.Online = append(out.Online, name)
		}
		if protocol.IsProxy(s.spec.Type) {
			out.Servers = make(map[string]string, len(s.playerServer))
			for name, srv := range s.playerServer {
				out.Servers[name] = srv
			}
		}
	}
	for i := len(s.history) - 1; i >= 0; i-- {
		out.History = append(out.History, s.history[i])
	}
	s.mu.Unlock()
	sort.Strings(out.Online)
	readJSONFile(s.dir, "whitelist.json", &out.Whitelist)
	readJSONFile(s.dir, "ops.json", &out.Ops)
	readJSONFile(s.dir, "banned-players.json", &out.Banned)
	readJSONFile(s.dir, "banned-ips.json", &out.BannedIPs)
	if b, err := os.ReadFile(filepath.Join(s.dir, "server.properties")); err == nil {
		_, v := props.Parse(b)
		out.WhitelistEnabled = v["white-list"] == "true"
	}
	return out, nil
}

func cleanReason(r string) string {
	r = strings.Map(func(c rune) rune {
		if c < 0x20 || c == 0x7f {
			return ' '
		}
		return c
	}, r)
	r = strings.TrimSpace(r)
	if len(r) > 200 {
		r = r[:200]
	}
	return r
}

// PlayerAction exécute une action de modération via la console (le serveur
// doit tourner : il résout lui-même les pseudos en UUID).
func (m *Manager) PlayerAction(a protocol.PlayerAction) error {
	target := strings.TrimSpace(a.Target)
	needName := func() error {
		if !rePlayer.MatchString(target) {
			return errors.New("pseudo invalide")
		}
		return nil
	}
	needIP := func() error {
		if net.ParseIP(target) == nil {
			return errors.New("adresse IP invalide")
		}
		return nil
	}
	reason := cleanReason(a.Reason)
	withReason := func(cmd string) string {
		if reason != "" {
			return cmd + " " + reason
		}
		return cmd
	}
	var cmd string
	var err error
	switch a.Action {
	case protocol.PlayerWhitelistOn:
		cmd = "whitelist on"
	case protocol.PlayerWhitelistOff:
		cmd = "whitelist off"
	case protocol.PlayerWhitelistAdd:
		err, cmd = needName(), "whitelist add "+target
	case protocol.PlayerWhitelistRemove:
		err, cmd = needName(), "whitelist remove "+target
	case protocol.PlayerOp:
		err, cmd = needName(), "op "+target
	case protocol.PlayerDeop:
		err, cmd = needName(), "deop "+target
	case protocol.PlayerKick:
		err, cmd = needName(), withReason("kick "+target)
	case protocol.PlayerBan:
		err, cmd = needName(), withReason("ban "+target)
	case protocol.PlayerPardon:
		err, cmd = needName(), "pardon "+target
	case protocol.PlayerBanIP:
		err, cmd = needIP(), withReason("ban-ip "+target)
	case protocol.PlayerPardonIP:
		err, cmd = needIP(), "pardon-ip "+target
	default:
		return fmt.Errorf("action inconnue %q", a.Action)
	}
	if err != nil {
		return err
	}
	s, err := m.get(a.ID)
	if err != nil {
		return err
	}
	if protocol.IsProxy(s.spec.Type) {
		return errors.New("modération indisponible sur le proxy : agir sur le serveur backend")
	}
	s.mu.Lock()
	running := s.status == protocol.StatusRunning
	s.mu.Unlock()
	if !running {
		return errors.New("le serveur doit être démarré pour gérer les joueurs")
	}
	return m.Command(a.ID, cmd)
}

// ---------- Sauvegardes ----------

func (m *Manager) backupDir(id string) string { return filepath.Join(m.backupsDir, id) }

func (m *Manager) saveOffMarker(id string) string { return filepath.Join(m.backupDir(id), ".save-off") }

// recoverSaveOff relance save-on si une sauvegarde à chaud a été interrompue.
func (m *Manager) recoverSaveOff(s *server) {
	marker := m.saveOffMarker(s.spec.ID)
	if !fileExists(marker) {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		if err := m.Command(s.spec.ID, "save-on"); err != nil {
			m.log.Warn("réactivation de save-on", "server", s.spec.ID, "err", err)
			return
		}
		_ = os.Remove(marker)
	}()
}

// skipBackup : fichiers internes et dossiers régénérés au démarrage exclus
// des archives (Paper/Purpur ré-extraient libraries/ et versions/ depuis
// server.jar ; Fabric les retélécharge).
func skipBackup(rel string, d fs.DirEntry) bool {
	switch {
	case d.IsDir() && (rel == "cache" || rel == "logs" || rel == "libraries" || rel == "versions"):
		return true
	case files.Hidden[rel], strings.Contains(rel, ".minager-upload-"), strings.HasSuffix(rel, ".minager-tmp"):
		return true
	}
	return false
}

// ListBackups liste les sauvegardes (plus récentes d'abord).
func (m *Manager) ListBackups(id string) (protocol.BackupList, error) {
	s, err := m.get(id)
	if err != nil {
		return protocol.BackupList{}, err
	}
	out := protocol.BackupList{Backups: []protocol.BackupInfo{}}
	s.mu.Lock()
	out.Running = s.backupOp
	s.mu.Unlock()
	ents, err := os.ReadDir(m.backupDir(id))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, e := range ents {
		mm := reBackupName.FindStringSubmatch(e.Name())
		if mm == nil || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		at, err := time.ParseInLocation("20060102-150405", mm[1], time.Local)
		if err != nil {
			at = info.ModTime()
		}
		out.Backups = append(out.Backups, protocol.BackupInfo{Name: e.Name(), Size: info.Size(), CreatedAt: at, Auto: mm[2] != ""})
	}
	sort.Slice(out.Backups, func(i, j int) bool { return out.Backups[i].Name > out.Backups[j].Name })
	return out, nil
}

// CreateBackup lance une sauvegarde en tâche de fond (résultat par événement).
func (m *Manager) CreateBackup(id string, auto bool) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	switch {
	case s.status == protocol.StatusInstalling:
		s.mu.Unlock()
		return errors.New("installation en cours")
	case s.backupOp != "":
		op := s.backupOp
		s.mu.Unlock()
		return fmt.Errorf("%s déjà en cours", opLabel(op))
	}
	s.backupOp = "backup"
	s.lastBackup, s.backupScan = time.Now(), true
	s.mu.Unlock()
	name := time.Now().Format("20060102-150405")
	if auto {
		name += "-auto"
	}
	name += ".tar.zst"
	m.emitter().Backup(protocol.BackupStatus{ID: id, Op: "backup", Running: true, Name: name})
	go m.runBackup(s, name, auto)
	return nil
}

func opLabel(op string) string {
	if op == "restore" {
		return "restauration"
	}
	return "sauvegarde"
}

func (m *Manager) runBackup(s *server, name string, auto bool) {
	id := s.spec.ID
	say := func(msg string) { m.consoleLine(s, "[minager] "+msg) }
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	start := time.Now()
	say("Sauvegarde " + name + "…")
	err := func() error {
		if err := os.MkdirAll(m.backupDir(id), 0o750); err != nil {
			return err
		}
		s.mu.Lock()
		// proxy : pas de monde à figer (save-off / save-all)
		running := s.status == protocol.StatusRunning && !protocol.IsProxy(s.spec.Type)
		var wait chan struct{}
		if running {
			wait = make(chan struct{})
			s.saveWait = wait
		}
		s.mu.Unlock()
		if running {
			defer func() {
				s.mu.Lock()
				if s.saveWait == wait {
					s.saveWait = nil
				}
				s.mu.Unlock()
			}()
			// marqueur : un agent arrêté pendant la sauvegarde réactive
			// l'enregistrement automatique à son redémarrage (Load)
			marker := m.saveOffMarker(id)
			_ = os.WriteFile(marker, nil, 0o600)
			defer os.Remove(marker)
			if err := m.Command(id, "save-off"); err == nil {
				defer func() { _ = m.Command(id, "save-on") }()
				if err := m.Command(id, "save-all flush"); err == nil {
					select {
					case <-wait:
					case <-time.After(saveTimeout):
						say("pas de confirmation de save-all, archivage quand même")
					}
				}
			}
		}
		return archive.Create(ctx, s.dir, filepath.Join(m.backupDir(id), name), skipBackup)
	}()
	st := protocol.BackupStatus{ID: id, Op: "backup", Name: name}
	if err != nil {
		st.Error = err.Error()
		say("échec de la sauvegarde : " + err.Error())
	} else {
		say(fmt.Sprintf("Sauvegarde terminée en %s.", time.Since(start).Round(time.Second)))
		if auto {
			m.pruneBackups(s)
		}
	}
	s.mu.Lock()
	s.backupOp = ""
	s.mu.Unlock()
	m.emitter().Backup(st)
}

// pruneBackups applique la rétention aux sauvegardes automatiques.
func (m *Manager) pruneBackups(s *server) {
	s.mu.Lock()
	keep := s.spec.BackupKeep
	s.mu.Unlock()
	if keep <= 0 {
		return
	}
	list, err := m.ListBackups(s.spec.ID)
	if err != nil {
		return
	}
	n := 0
	for _, b := range list.Backups {
		if !b.Auto {
			continue
		}
		if n++; n > keep {
			if err := os.Remove(filepath.Join(m.backupDir(s.spec.ID), b.Name)); err == nil {
				m.consoleLine(s, "[minager] rétention : "+b.Name+" supprimée")
			}
		}
	}
}

// scheduleBackup lance la sauvegarde planifiée quand elle est due (serveur en
// marche depuis au moins une minute).
func (m *Manager) scheduleBackup(s *server) {
	s.mu.Lock()
	interval, status, op := s.spec.BackupIntervalHours, s.status, s.backupOp
	scanned, last, started := s.backupScan, s.lastBackup, s.startedAt
	s.mu.Unlock()
	if interval <= 0 || status != protocol.StatusRunning || op != "" || time.Since(started) < time.Minute {
		return
	}
	if !scanned {
		if list, err := m.ListBackups(s.spec.ID); err == nil && len(list.Backups) > 0 {
			last = list.Backups[0].CreatedAt
		}
		s.mu.Lock()
		s.lastBackup, s.backupScan = last, true
		s.mu.Unlock()
	}
	if time.Since(last) < time.Duration(interval)*time.Hour {
		return
	}
	if err := m.CreateBackup(s.spec.ID, true); err != nil {
		m.log.Warn("sauvegarde planifiée", "server", s.spec.ID, "err", err)
	}
}

func (m *Manager) backupPath(id, name string) (string, error) {
	if !reBackupName.MatchString(name) {
		return "", errors.New("nom de sauvegarde invalide")
	}
	p := filepath.Join(m.backupDir(id), name)
	if !fileExists(p) {
		return "", errors.New("sauvegarde introuvable")
	}
	return p, nil
}

// DeleteBackup supprime une sauvegarde.
func (m *Manager) DeleteBackup(id, name string) error {
	if _, err := m.get(id); err != nil {
		return err
	}
	p, err := m.backupPath(id, name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// ReadBackup lit un bloc d'archive (téléchargement).
func (m *Manager) ReadBackup(p protocol.BackupReadParams) (protocol.FileChunk, error) {
	if _, err := m.get(p.ID); err != nil {
		return protocol.FileChunk{}, err
	}
	if _, err := m.backupPath(p.ID, p.Name); err != nil {
		return protocol.FileChunk{}, err
	}
	r, err := os.OpenRoot(m.backupDir(p.ID))
	if err != nil {
		return protocol.FileChunk{}, err
	}
	defer r.Close()
	return files.ReadRoot(r, p.Name, p.Offset, p.Limit)
}

// RestoreBackup remplace les données du serveur (arrêté) par une sauvegarde,
// en tâche de fond. Les données actuelles sont déplacées dans .deleted/.
func (m *Manager) RestoreBackup(id, name string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	if _, err := m.backupPath(id, name); err != nil {
		return err
	}
	s.mu.Lock()
	switch {
	case s.backupOp != "":
		op := s.backupOp
		s.mu.Unlock()
		return fmt.Errorf("%s déjà en cours", opLabel(op))
	case s.status == protocol.StatusRunning, s.status == protocol.StatusStarting,
		s.status == protocol.StatusStopping, s.status == protocol.StatusInstalling:
		s.mu.Unlock()
		return errors.New("arrêter le serveur avant de restaurer")
	}
	s.backupOp = "restore"
	s.mu.Unlock()
	m.emitter().Backup(protocol.BackupStatus{ID: id, Op: "restore", Running: true, Name: name})
	go m.runRestore(s, name)
	return nil
}

func (m *Manager) runRestore(s *server, name string) {
	id := s.spec.ID
	say := func(msg string) { m.consoleLine(s, "[minager] "+msg) }
	s.op.Lock()
	err := m.restore(s, name)
	s.op.Unlock()
	st := protocol.BackupStatus{ID: id, Op: "restore", Name: name}
	if err != nil {
		st.Error = err.Error()
		say("échec de la restauration : " + err.Error())
	} else {
		say("Restauration de " + name + " terminée.")
	}
	s.mu.Lock()
	s.backupOp = ""
	s.mu.Unlock()
	if err == nil {
		m.setStatus(s, protocol.StatusStopped, "")
	}
	m.emitter().Backup(st)
}

func (m *Manager) restore(s *server, name string) error {
	id := s.spec.ID
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	if st, err := m.rt.State(ctx, id); err != nil {
		return err
	} else if st.Running {
		return errors.New("le serveur tourne encore")
	}
	src := filepath.Join(m.backupDir(id), name)
	m.consoleLine(s, "[minager] Restauration de "+name+"…")
	tmp := filepath.Join(m.serversDir, ".restore-"+id)
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := archive.Extract(ctx, src, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	trash := filepath.Join(m.serversDir, ".deleted")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	old := filepath.Join(trash, id+"-avant-restauration-"+time.Now().Format("20060102-150405"))
	if fileExists(s.dir) {
		if err := os.Rename(s.dir, old); err != nil {
			_ = os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, s.dir); err != nil {
		_ = os.Rename(old, s.dir)
		return err
	}
	m.consoleLine(s, "[minager] anciennes données conservées dans "+old)
	return nil
}
