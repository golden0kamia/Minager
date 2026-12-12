// Package protocol définit les messages échangés entre le panel et les agents
// sur la connexion WebSocket mTLS (agent → panel, connexion sortante).
package protocol

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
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
	MethodConsoleTail   = "console.tail"
)

// Événements agent → panel.
const (
	EventHello        = "agent.hello"
	EventHostStats    = "host.stats"
	EventServerStatus = "server.status"
	EventServerStats  = "server.stats"
	EventConsoleLine  = "console.line"
)

// Types de serveur supportés.
const (
	ServerPaper  = "paper"
	ServerPurpur = "purpur"
	ServerFabric = "fabric"
)

// ValidServerType indique si le type est supporté.
func ValidServerType(t string) bool {
	return t == ServerPaper || t == ServerPurpur || t == ServerFabric
}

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
