// Package runtime abstrait l'exécution des serveurs Minecraft (Podman en
// production, processus local pour le développement).
package runtime

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

// ErrNotFound : le conteneur/processus n'existe pas.
var ErrNotFound = errors.New("introuvable")

// State décrit l'état d'exécution.
type State struct {
	Exists   bool
	Running  bool
	ExitCode int
}

// Stats : métriques instantanées.
type Stats struct {
	CPUPercent float64
	MemUsed    uint64
	MemLimit   uint64
	NetRx      uint64
	NetTx      uint64
}

// Runtime exécute les serveurs.
type Runtime interface {
	Name() string
	// Prepare (re)crée l'environnement d'exécution (image + conteneur).
	Prepare(ctx context.Context, spec protocol.ServerSpec, dir string) error
	Start(ctx context.Context, spec protocol.ServerSpec, dir string) error
	// SendLine écrit une ligne sur la console du serveur (dir = dossier du serveur).
	SendLine(ctx context.Context, id, dir, line string) error
	Kill(ctx context.Context, id string) error
	Remove(ctx context.Context, id string) error
	State(ctx context.Context, id string) (State, error)
	Stats(ctx context.Context, id string) (Stats, error)
	// Follow appelle fn pour chaque ligne de sortie ; bloque jusqu'à l'arrêt du
	// serveur ou l'annulation du contexte.
	Follow(ctx context.Context, id string, opts FollowOpts, fn func(line string)) error
}

// JavaArgs construit la ligne de commande Java.
func JavaArgs(spec protocol.ServerSpec) []string {
	mem := spec.MemoryMB
	if mem <= 0 {
		mem = 2048
	}
	args := []string{"java", "-Xms" + strconv.Itoa(mem) + "M", "-Xmx" + strconv.Itoa(mem) + "M"}
	args = append(args, spec.JVMFlags...)
	args = append(args, "-jar", "server.jar")
	if protocol.IsProxy(spec.Type) {
		return args // Velocity n'a pas d'interface graphique à désactiver
	}
	return append(args, "nogui")
}

// ContainerName renvoie le nom du conteneur d'un serveur.
func ContainerName(id string) string { return "minager-" + id }

// MemoryLimitBytes : limite du conteneur = heap + marge hors-heap de la JVM
// (metaspace, threads, buffers natifs). Mesuré : heap 2 Go + flags Aikar
// (AlwaysPreTouch) ≈ 2,6 Go de RSS ; marge = max(1 Go, 30 % du heap).
func MemoryLimitBytes(memMB int) int64 {
	overhead := memMB * 30 / 100
	if overhead < 1024 {
		overhead = 1024
	}
	return int64(memMB+overhead) * 1024 * 1024
}

// New crée un runtime par nom.
func New(name, podmanSocket, bindAddr string, mountOpts []string) (Runtime, error) {
	switch name {
	case "podman":
		return NewPodman(podmanSocket, bindAddr, mountOpts), nil
	case "process":
		return NewProcess(), nil
	default:
		return nil, fmt.Errorf("runtime inconnu %q (podman|process)", name)
	}
}

// pollUntil attend que cond soit vrai ou que le délai expire.
func pollUntil(ctx context.Context, timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
	}
	return cond()
}
