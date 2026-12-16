// Package protocol définit les messages échangés entre le panel et les agents
// sur la connexion WebSocket mTLS (agent → panel, connexion sortante).
package protocol

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Version du protocole, envoyée dans le hello de l'agent.
const Version = 1

// Types d'enveloppe.
const (
	TypeRequest  = "req"
	TypeResponse = "res"
	TypeEvent    = "event"
)

// Message est l'enveloppe unique transportée sur le WebSocket.
type Message struct {
	Type   string          `json:"type"`
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"` // req
	Event  string          `json:"event,omitempty"`  // event
	Data   json.RawMessage `json:"data,omitempty"`   // params (req), result (res), payload (event)
	Error  string          `json:"error,omitempty"`  // res
}

// Méthodes panel → agent.
const (
	MethodServerCreate  = "server.create"
	MethodServerStart   = "server.start"
	MethodServerStop    = "server.stop"
	MethodServerRestart = "server.restart"
	MethodServerKill    = "server.kill"
	MethodServerDelete  = "server.delete"
	MethodServerCommand = "server.command"
	MethodServerUpdate  = "server.update"
	MethodConsoleTail   = "console.tail"

	MethodFilesList   = "files.list"
	MethodFilesRead   = "files.read"
	MethodFilesWrite  = "files.write"
	MethodFilesMkdir  = "files.mkdir"
	MethodFilesDelete = "files.delete"
	MethodFilesRename = "files.rename"

	MethodPropertiesGet = "properties.get"
	MethodPropertiesSet = "properties.set"

	MethodPlayersGet    = "players.get"
	MethodPlayersAction = "players.action"

	MethodBackupList    = "backup.list"
	MethodBackupCreate  = "backup.create"
	MethodBackupRestore = "backup.restore"
	MethodBackupDelete  = "backup.delete"
	MethodBackupRead    = "backup.read"

	MethodVelocityConfigGet = "velocity.config.get"
	MethodVelocityConfigSet = "velocity.config.set"
	MethodVelocitySecret    = "velocity.secret"
	MethodForwardingSet     = "forwarding.set"
)

// Événements agent → panel.
const (
	EventHello        = "agent.hello"
	EventHostStats    = "host.stats"
	EventServerStatus = "server.status"
	EventServerStats  = "server.stats"
	EventConsoleLine  = "console.line"
	EventBackupStatus = "backup.status"
)

// ChunkSize : taille maximale d'un bloc de fichier par message (le WebSocket
// limite les messages à 4 Mio, les données sont encodées en base64).
const ChunkSize = 1 << 20

// Types de serveur supportés.
const (
	ServerPaper  = "paper"
	ServerPurpur = "purpur"
	ServerFabric = "fabric"
	// ServerVelocity : proxy Velocity (seul service exposé à Internet).
	ServerVelocity = "velocity"
)

// ValidServerType indique si le type est supporté.
func ValidServerType(t string) bool {
	return t == ServerPaper || t == ServerPurpur || t == ServerFabric || t == ServerVelocity
}

// IsProxy indique si le type est un proxy (pas de monde, pas de
// server.properties, pas d'EULA).
func IsProxy(t string) bool { return t == ServerVelocity }

// Statuts d'un serveur.
const (
	StatusInstalling = "installing"
	StatusStopped    = "stopped"
	StatusStarting   = "starting"
	StatusRunning    = "running"
	StatusStopping   = "stopping"
	StatusCrashed    = "crashed"
	StatusError      = "error"
	StatusUnknown    = "unknown" // agent déconnecté
)

// ServerSpec décrit un serveur ; le panel en est la source de vérité,
// l'agent en garde une copie locale.
type ServerSpec struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	MCVersion  string   `json:"mc_version"`
	MemoryMB   int      `json:"memory_mb"`
	Port       int      `json:"port"`
	JavaImage  string   `json:"java_image,omitempty"` // vide = choisi selon la version MC
	JVMFlags   []string `json:"jvm_flags,omitempty"`
	AcceptEULA bool     `json:"accept_eula"`

	AutoRestart         bool `json:"auto_restart"`
	AutoRestartMax      int  `json:"auto_restart_max"`      // tentatives avant abandon
	BackupKeep          int  `json:"backup_keep"`           // 0 = illimité
	BackupIntervalHours int  `json:"backup_interval_hours"` // 0 = pas de sauvegarde planifiée
}

// ---------- Fichiers ----------

// FilePath cible un chemin relatif au dossier du serveur.
type FilePath struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// FileEntry : une entrée de répertoire.
type FileEntry struct {
	Name    string    `json:"name"`
	Dir     bool      `json:"dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// FileList : contenu d'un répertoire.
type FileList struct {
	Path    string      `json:"path"`
	Entries []FileEntry `json:"entries"`
}

// FileReadParams lit un bloc de fichier.
type FileReadParams struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Offset int64  `json:"offset"`
	Limit  int    `json:"limit"` // borné à ChunkSize
}

// FileChunk : bloc lu ; Size = taille totale du fichier.
type FileChunk struct {
	Data []byte `json:"data"`
	Size int64  `json:"size"`
	EOF  bool   `json:"eof"`
}

// FileWriteParams écrit un fichier par blocs. Les blocs sont écrits dans un
// fichier temporaire propre à Upload (Offset 0 le crée) ; Done le renomme en
// Path (écriture atomique).
type FileWriteParams struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Upload string `json:"upload"`
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"`
	Done   bool   `json:"done"`
}

// FileRenameParams renomme / déplace un fichier.
type FileRenameParams struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

// ---------- server.properties ----------

// Properties : valeurs de server.properties (clés dans l'ordre du fichier).
type Properties struct {
	ID     string            `json:"id"`
	Keys   []string          `json:"keys,omitempty"`
	Values map[string]string `json:"values"`
}

// ---------- Joueurs ----------

// PlayerEntry : entrée de whitelist.json / ops.json.
type PlayerEntry struct {
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Level int    `json:"level,omitempty"`
}

// BanEntry : entrée de banned-players.json / banned-ips.json.
type BanEntry struct {
	UUID    string `json:"uuid,omitempty"`
	Name    string `json:"name,omitempty"`
	IP      string `json:"ip,omitempty"`
	Created string `json:"created,omitempty"`
	Source  string `json:"source,omitempty"`
	Expires string `json:"expires,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// PlayerEvent : connexion ou déconnexion observée dans la console.
type PlayerEvent struct {
	Name string    `json:"name"`
	Join bool      `json:"join"`
	At   time.Time `json:"at"`
}

// PlayersInfo : état des joueurs d'un serveur.
type PlayersInfo struct {
	Running          bool          `json:"running"`
	Online           []string      `json:"online"`
	WhitelistEnabled bool          `json:"whitelist_enabled"`
	Whitelist        []PlayerEntry `json:"whitelist"`
	Ops              []PlayerEntry `json:"ops"`
	Banned           []BanEntry    `json:"banned"`
	BannedIPs        []BanEntry    `json:"banned_ips"`
	History          []PlayerEvent `json:"history"`
	// Servers : serveur backend de chaque joueur connecté (proxy uniquement).
	Servers map[string]string `json:"servers,omitempty"`
}

// Actions sur les joueurs (envoyées comme commandes console).
const (
	PlayerWhitelistAdd    = "whitelist.add"
	PlayerWhitelistRemove = "whitelist.remove"
	PlayerWhitelistOn     = "whitelist.on"
	PlayerWhitelistOff    = "whitelist.off"
	PlayerOp              = "op"
	PlayerDeop            = "deop"
	PlayerKick            = "kick"
	PlayerBan             = "ban"
	PlayerPardon          = "pardon"
	PlayerBanIP           = "ban-ip"
	PlayerPardonIP        = "pardon-ip"
)

// PlayerAction : action de modération.
type PlayerAction struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Target string `json:"target"` // pseudo ou IP
	Reason string `json:"reason,omitempty"`
}

// ---------- Velocity ----------

// VelocityServer : serveur backend déclaré dans velocity.toml.
type VelocityServer struct {
	Name    string `json:"name"`
	Address string `json:"address"` // hôte:port
}

// ForcedHost : nom d'hôte → serveurs à essayer.
type ForcedHost struct {
	Host    string   `json:"host"`
	Servers []string `json:"servers"`
}

// VelocityConfig : réglages de velocity.toml gérés par le panel.
type VelocityConfig struct {
	ID              string           `json:"id"`
	Bind            string           `json:"bind"` // géré par Minager (port du serveur)
	MOTD            string           `json:"motd"`
	ShowMaxPlayers  int              `json:"show_max_players"`
	OnlineMode      bool             `json:"online_mode"`
	ForwardingMode  string           `json:"forwarding_mode"`  // none | legacy | bungeeguard | modern
	PingPassthrough string           `json:"ping_passthrough"` // disabled | mods | description | all
	Servers         []VelocityServer `json:"servers"`
	Try             []string         `json:"try"`
	ForcedHosts     []ForcedHost     `json:"forced_hosts"`
	SecretSet       bool             `json:"secret_set"` // forwarding.secret présent
	Reloaded        bool             `json:"reloaded,omitempty"`
}

// VelocitySecret : secret de forwarding du proxy (forwarding.secret).
type VelocitySecret struct {
	Secret string `json:"secret"`
}

// Modes de forwarding Velocity.
const (
	ForwardingNone        = "none"
	ForwardingLegacy      = "legacy"
	ForwardingBungeeGuard = "bungeeguard"
	ForwardingModern      = "modern"
)

// ForwardingParams configure un serveur backend pour le forwarding moderne
// de Velocity (pris en compte au prochain démarrage).
type ForwardingParams struct {
	ID         string `json:"id"`
	Enabled    bool   `json:"enabled"`
	Secret     string `json:"secret"`
	OnlineMode bool   `json:"online_mode"` // online-mode du proxy
}

// ForwardingResult : fichier modifié et remarque éventuelle.
type ForwardingResult struct {
	File string `json:"file"`
	Note string `json:"note,omitempty"`
}

// ---------- Sauvegardes ----------

// BackupInfo : une archive de sauvegarde.
type BackupInfo struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	Auto      bool      `json:"auto"`
}

// BackupList : sauvegardes d'un serveur et opération en cours.
type BackupList struct {
	Backups []BackupInfo `json:"backups"`
	Running string       `json:"running,omitempty"` // "backup" | "restore" | ""
}

// BackupRef cible une sauvegarde.
type BackupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BackupReadParams lit un bloc d'archive (téléchargement).
type BackupReadParams struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Offset int64  `json:"offset"`
	Limit  int    `json:"limit"`
}

// BackupStatus : début / fin d'une sauvegarde ou d'une restauration.
type BackupStatus struct {
	ID      string `json:"id"`
	Op      string `json:"op"` // "backup" | "restore"
	Running bool   `json:"running"`
	Name    string `json:"name,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ServerRef cible un serveur existant.
type ServerRef struct {
	ID string `json:"id"`
}

// CommandParams envoie une commande console.
type CommandParams struct {
	ID      string `json:"id"`
	Command string `json:"command"`
}

// ConsoleTailResult renvoie les dernières lignes de console.
type ConsoleTailResult struct {
	Lines []string `json:"lines"`
}

// Hello est envoyé par l'agent à chaque connexion.
type Hello struct {
	ProtocolVersion int            `json:"protocol_version"`
	AgentVersion    string         `json:"agent_version"`
	Hostname        string         `json:"hostname"`
	OS              string         `json:"os"`
	Arch            string         `json:"arch"`
	CPUs            int            `json:"cpus"`
	MemTotalMB      int64          `json:"mem_total_mb"`
	Runtime         string         `json:"runtime"`
	BindAddr        string         `json:"bind_addr,omitempty"` // IP où les ports MC sont publiés
	Servers         []ServerStatus `json:"servers"`
}

// ServerStatus est publié à chaque changement d'état.
type ServerStatus struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// ServerStats : métriques conteneur (toutes les 5 s quand le serveur tourne).
type ServerStats struct {
	ID           string  `json:"id"`
	CPUPercent   float64 `json:"cpu_percent"`
	MemUsedMB    float64 `json:"mem_used_mb"`
	MemLimitMB   float64 `json:"mem_limit_mb"`
	NetRxBytes   uint64  `json:"net_rx_bytes"`
	NetTxBytes   uint64  `json:"net_tx_bytes"`
	DiskUsedMB   float64 `json:"disk_used_mb"`
	Players      int     `json:"players"`
	PlayersMax   int     `json:"players_max"`
	PlayersKnown bool    `json:"players_known"`
}

// HostStats : ressources de la machine de l'agent.
type HostStats struct {
	CPUPercent  float64 `json:"cpu_percent"`
	MemUsedMB   float64 `json:"mem_used_mb"`
	MemTotalMB  float64 `json:"mem_total_mb"`
	DiskUsedGB  float64 `json:"disk_used_gb"`
	DiskTotalGB float64 `json:"disk_total_gb"`
	Load1       float64 `json:"load1"`
}

// ConsoleLine : une ligne de console d'un serveur.
type ConsoleLine struct {
	ID   string `json:"id"`
	Line string `json:"line"`
}

// EnrollRequest est envoyée par l'agent au panel avec le jeton à usage unique.
type EnrollRequest struct {
	Secret string `json:"secret"`
	CSR    string `json:"csr"` // PEM
}

// EnrollResponse contient le certificat client signé par la CA du panel.
type EnrollResponse struct {
	AgentID string `json:"agent_id"`
	Cert    string `json:"cert"` // PEM
	CA      string `json:"ca"`   // PEM
}

// JavaImageFor choisit une image Java adaptée à la version de Minecraft.
func JavaImageFor(mcVersion string) string {
	return "docker.io/library/eclipse-temurin:" + strconv.Itoa(JavaMajorFor(mcVersion)) + "-jre"
}

// JavaImageForSpec choisit l'image Java d'un serveur (version de Velocity
// pour le proxy, de Minecraft sinon).
func JavaImageForSpec(spec ServerSpec) string {
	if spec.Type == ServerVelocity {
		return "docker.io/library/eclipse-temurin:" + strconv.Itoa(VelocityJavaMajor(spec.MCVersion)) + "-jre"
	}
	return JavaImageFor(spec.MCVersion)
}

// VelocityJavaMajor : Velocity 4.x requiert Java 25, 3.5 Java 21, avant Java 17.
func VelocityJavaMajor(v string) int {
	major, minor, _ := parseMC(v)
	switch {
	case major >= 4:
		return 25
	case major == 3 && minor >= 5:
		return 21
	default:
		return 17
	}
}

// JavaMajorFor renvoie la version majeure de Java requise.
//   - 26.x et plus (nouvelle numérotation) : Java 25
//   - 1.20.5+ / 1.21 : Java 21
//   - 1.17 – 1.20.4 : Java 17
//   - plus ancien : Java 8
func JavaMajorFor(v string) int {
	major, minor, patch := parseMC(v)
	switch {
	case major >= 26:
		return 25
	case major == 1 && (minor > 20 || (minor == 20 && patch >= 5)):
		return 21
	case major == 1 && minor >= 17:
		return 17
	case major == 1:
		return 8
	default:
		return 21
	}
}

func parseMC(v string) (int, int, int) {
	// retire les suffixes -rc-1, -pre3…
	if i := strings.IndexAny(v, "- "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	n := [3]int{}
	for i := 0; i < len(parts) && i < 3; i++ {
		x, err := strconv.Atoi(parts[i])
		if err != nil {
			return 0, 0, 0
		}
		n[i] = x
	}
	return n[0], n[1], n[2]
}

// Encode construit un message avec des données sérialisées.
func Encode(m Message, data any) (Message, error) {
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return m, fmt.Errorf("encode %s: %w", m.Method+m.Event, err)
		}
		m.Data = b
	}
	return m, nil
}
