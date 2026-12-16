// Commande minager-agent : agent par machine (Podman, console, métriques).
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/golden0kamia/minager/agent/internal/hoststats"
	"github.com/golden0kamia/minager/agent/internal/identity"
	"github.com/golden0kamia/minager/agent/internal/link"
	"github.com/golden0kamia/minager/agent/internal/manager"
	"github.com/golden0kamia/minager/agent/internal/runtime"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func defaultSocket() string {
	if os.Geteuid() != 0 {
		if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
			return filepath.Join(d, "podman", "podman.sock")
		}
	}
	return "/run/podman/podman.sock"
}

func defaultDataDir() string {
	if os.Geteuid() == 0 {
		return "/var/lib/minager-agent"
	}
	if d, err := os.UserHomeDir(); err == nil {
		return filepath.Join(d, ".local", "share", "minager-agent")
	}
	return "minager-agent-data"
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage :
  minager-agent enroll --token <jeton> [--data-dir DIR]
  minager-agent run [options]   (minager-agent run -h pour la liste)
  minager-agent version
`)
	os.Exit(2)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	switch os.Args[1] {
	case "version", "--version":
		fmt.Println("minager-agent", link.Version)
	case "enroll":
		fs := flag.NewFlagSet("enroll", flag.ExitOnError)
		token := fs.String("token", os.Getenv("MINAGER_ENROLL_TOKEN"), "jeton d'enrôlement (MINAGER_ENROLL_TOKEN)")
		dataDir := fs.String("data-dir", env("MINAGER_DATA_DIR", defaultDataDir()), "répertoire de données (MINAGER_DATA_DIR)")
		_ = fs.Parse(os.Args[2:])
		if *token == "" {
			fmt.Fprintln(os.Stderr, "--token requis")
			os.Exit(2)
		}
		id, err := identity.Enroll(context.Background(), *token, *dataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "erreur:", err)
			os.Exit(1)
		}
		fmt.Printf("Agent enrôlé : id=%s panel=%s (données : %s)\n", id.AgentID, id.PanelURL, *dataDir)
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		dataDir := fs.String("data-dir", env("MINAGER_DATA_DIR", defaultDataDir()), "répertoire de données (MINAGER_DATA_DIR)")
		serversDir := fs.String("servers-dir", os.Getenv("MINAGER_SERVERS_DIR"), "répertoire des serveurs (MINAGER_SERVERS_DIR, défaut <data-dir>/servers)")
		backupsDir := fs.String("backups-dir", os.Getenv("MINAGER_BACKUPS_DIR"), "répertoire des sauvegardes (MINAGER_BACKUPS_DIR, défaut <data-dir>/backups)")
		rtName := fs.String("runtime", env("MINAGER_RUNTIME", "podman"), "podman | process (dev) (MINAGER_RUNTIME)")
		socket := fs.String("podman-socket", env("MINAGER_PODMAN_SOCKET", defaultSocket()), "socket API Podman (MINAGER_PODMAN_SOCKET)")
		bind := fs.String("bind-addr", env("MINAGER_BIND_ADDR", "127.0.0.1"), "adresse hôte où publier les ports MC, IP privée (MINAGER_BIND_ADDR)")
		mountOpts := fs.String("mount-options", env("MINAGER_MOUNT_OPTIONS", "Z"), "options du montage /data, séparées par des virgules (MINAGER_MOUNT_OPTIONS)")
		_ = fs.Parse(os.Args[2:])
		if *serversDir == "" {
			*serversDir = filepath.Join(*dataDir, "servers")
		}
		abs, err := filepath.Abs(*serversDir)
		if err != nil {
			fatal(log, err)
		}
		id, err := identity.Load(*dataDir)
		if err != nil {
			fatal(log, err)
		}
		var opts []string
		for _, o := range strings.Split(*mountOpts, ",") {
			if o = strings.TrimSpace(o); o != "" {
				opts = append(opts, o)
			}
		}
		rt, err := runtime.New(*rtName, *socket, *bind, opts)
		if err != nil {
			fatal(log, err)
		}
		if rt.Name() == "podman" {
			if err := runtime.CheckServersDir(abs); err != nil {
				fatal(log, err)
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		m := manager.New(rt, *dataDir, abs, log)
		if *backupsDir != "" {
			babs, err := filepath.Abs(*backupsDir)
			if err != nil {
				fatal(log, err)
			}
			m.SetBackupsDir(babs)
		}
		if err := m.Load(ctx); err != nil {
			fatal(log, err)
		}
		go m.Monitor(ctx)
		bindAddr := *bind
		if rt.Name() == "process" {
			bindAddr = "127.0.0.1" // processus locaux : ports ouverts sur toutes les interfaces
		}
		l := &link.Link{ID: id, Manager: m, Host: hoststats.New(abs), Runtime: rt.Name(), BindAddr: bindAddr, Log: log}
		log.Info("démarrage de l'agent", "version", link.Version, "runtime", rt.Name(), "servers_dir", abs)
		l.Run(ctx)
		if rt.Name() == "process" {
			log.Info("arrêt des serveurs (runtime process)")
			m.StopAll()
		}
	default:
		usage()
	}
}

func fatal(log *slog.Logger, err error) {
	log.Error(err.Error())
	os.Exit(1)
}
