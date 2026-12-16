package manager

// Proxy Velocity : velocity.toml, secret de forwarding, et configuration du
// forwarding moderne sur les serveurs backend.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/golden0kamia/minager/agent/internal/velocitycfg"
	"github.com/golden0kamia/minager/internal/protocol"
)

const (
	velocityFile = "velocity.toml"
	secretFile   = "forwarding.secret"
)

var errNoProperties = errors.New("pas de server.properties sur un proxy Velocity")

// velocityBind : Velocity écoute sur toutes les interfaces, sur le port du
// serveur (réseau de l'hôte sous Podman, processus local sinon).
func velocityBind(spec protocol.ServerSpec) string {
	return "0.0.0.0:" + strconv.Itoa(spec.Port)
}

func writeAtomic(p string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".minager-tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// writeDefaultVelocity crée velocity.toml (forwarding moderne, aucun serveur)
// et un secret de forwarding, sans écraser des fichiers existants.
func writeDefaultVelocity(s *server) error {
	p := filepath.Join(s.dir, velocityFile)
	if !fileExists(p) {
		motd := "<#09add3>" + strings.ReplaceAll(s.spec.Name, "\n", " ")
		if err := writeAtomic(p, velocitycfg.Default(velocityBind(s.spec), motd), 0o644); err != nil {
			return err
		}
	}
	sp := filepath.Join(s.dir, secretFile)
	if !fileExists(sp) {
		return writeAtomic(sp, []byte(velocitycfg.NewSecret()), 0o600)
	}
	return nil
}

// prepareVelocity impose l'adresse d'écoute avant le démarrage et renvoie
// le nombre de joueurs affiché.
func (m *Manager) prepareVelocity(s *server) (int, error) {
	if err := writeDefaultVelocity(s); err != nil {
		return 0, err
	}
	p := filepath.Join(s.dir, velocityFile)
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, err
	}
	c, err := velocitycfg.Parse(b)
	if err != nil {
		return 0, err
	}
	if want := velocityBind(s.specCopy()); c.Bind != want {
		out, err := velocitycfg.SetBind(b, want)
		if err != nil {
			return 0, err
		}
		if err := writeAtomic(p, out, 0o644); err != nil {
			return 0, err
		}
	}
	return c.ShowMaxPlayers, nil
}

func (m *Manager) proxy(id string) (*server, error) {
	s, err := m.get(id)
	if err != nil {
		return nil, err
	}
	if !protocol.IsProxy(s.spec.Type) {
		return nil, errors.New("ce serveur n'est pas un proxy Velocity")
	}
	return s, nil
}

// VelocityConfig lit les réglages gérés de velocity.toml.
func (m *Manager) VelocityConfig(id string) (protocol.VelocityConfig, error) {
	s, err := m.proxy(id)
	if err != nil {
		return protocol.VelocityConfig{}, err
	}
	b, err := os.ReadFile(filepath.Join(s.dir, velocityFile))
	if errors.Is(err, fs.ErrNotExist) {
		return protocol.VelocityConfig{}, errors.New("velocity.toml introuvable : installation incomplète")
	}
	if err != nil {
		return protocol.VelocityConfig{}, err
	}
	c, err := velocitycfg.Parse(b)
	if err != nil {
		return protocol.VelocityConfig{}, err
	}
	c.ID = id
	c.SecretSet = m.secretOf(s) != ""
	return c, nil
}

// SetVelocityConfig enregistre velocity.toml (l'adresse d'écoute reste gérée
// par Minager) puis recharge la configuration si le proxy tourne.
func (m *Manager) SetVelocityConfig(c protocol.VelocityConfig) (protocol.VelocityConfig, error) {
	s, err := m.proxy(c.ID)
	if err != nil {
		return c, err
	}
	p := filepath.Join(s.dir, velocityFile)
	b, err := os.ReadFile(p)
	if err != nil {
		return c, err
	}
	c.Bind = velocityBind(s.specCopy())
	out, err := velocitycfg.Update(b, c)
	if err != nil {
		return c, err
	}
	if err := writeAtomic(p, out, 0o644); err != nil {
		return c, err
	}
	res, err := m.VelocityConfig(c.ID)
	if err != nil {
		return res, err
	}
	s.mu.Lock()
	running := s.status == protocol.StatusRunning
	s.mu.Unlock()
	if running {
		if err := m.Command(c.ID, "velocity reload"); err != nil {
			m.log.Warn("rechargement de Velocity", "server", c.ID, "err", err)
		} else {
			res.Reloaded = true
		}
	}
	return res, nil
}

func (m *Manager) secretOf(s *server) string {
	b, err := os.ReadFile(filepath.Join(s.dir, secretFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ForwardingSecret renvoie le secret de forwarding d'un proxy.
func (m *Manager) ForwardingSecret(id string) (string, error) {
	s, err := m.proxy(id)
	if err != nil {
		return "", err
	}
	sec := m.secretOf(s)
	if sec == "" {
		return "", errors.New("forwarding.secret absent ou vide")
	}
	return sec, nil
}

// SetForwarding configure le forwarding moderne de Velocity sur un serveur
// backend (Paper/Purpur : config/paper-global.yml ; Fabric : configuration
// du mod FabricProxy-Lite). Effectif au prochain démarrage.
func (m *Manager) SetForwarding(p protocol.ForwardingParams) (protocol.ForwardingResult, error) {
	s, err := m.get(p.ID)
	if err != nil {
		return protocol.ForwardingResult{}, err
	}
	spec := s.specCopy()
	if p.Enabled && (len(p.Secret) < 8 || len(p.Secret) > 256 || strings.ContainsAny(p.Secret, "\r\n")) {
		return protocol.ForwardingResult{}, errors.New("secret de forwarding invalide")
	}
	var rel string
	var update func([]byte) []byte
	res := protocol.ForwardingResult{}
	switch spec.Type {
	case protocol.ServerPaper, protocol.ServerPurpur:
		if maj, min, _ := mcVersion(spec.MCVersion); maj == 1 && min < 19 {
			return res, fmt.Errorf("forwarding automatique non pris en charge avant 1.19 (%s)", spec.MCVersion)
		}
		rel = velocitycfg.PaperGlobalFile
		update = func(b []byte) []byte { return velocitycfg.PaperGlobal(b, p.Enabled, p.OnlineMode, p.Secret) }
	case protocol.ServerFabric:
		if !p.Enabled {
			return protocol.ForwardingResult{File: velocitycfg.FabricProxyLiteFile,
				Note: "désactiver revient à retirer le mod FabricProxy-Lite de mods/"}, nil
		}
		rel = velocitycfg.FabricProxyLiteFile
		update = func(b []byte) []byte { return velocitycfg.FabricProxyLite(b, p.OnlineMode, p.Secret) }
		res.Note = "requiert le mod FabricProxy-Lite dans mods/"
	default:
		return res, errors.New("type de serveur sans forwarding Velocity")
	}
	path := filepath.Join(s.dir, rel)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	if err := writeAtomic(path, update(b), 0o644); err != nil {
		return res, err
	}
	res.File = rel
	state := "activé"
	if !p.Enabled {
		state = "désactivé"
	}
	m.consoleLine(s, fmt.Sprintf("[minager] forwarding Velocity %s (%s), effectif au prochain démarrage", state, rel))
	return res, nil
}

// mcVersion découpe une version Minecraft « 1.21.4 ».
func mcVersion(v string) (int, int, int) {
	if i := strings.IndexAny(v, "- "); i >= 0 {
		v = v[:i]
	}
	var n [3]int
	for i, part := range strings.SplitN(v, ".", 3) {
		x, err := strconv.Atoi(part)
		if err != nil {
			return 0, 0, 0
		}
		n[i] = x
	}
	return n[0], n[1], n[2]
}
