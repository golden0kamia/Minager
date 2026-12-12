// Commande minager-panel : backend central (API, auth, temps réel, CA agents).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/golden0kamia/minager/panel/internal/api"
	"github.com/golden0kamia/minager/panel/internal/auth"
	"github.com/golden0kamia/minager/panel/internal/hub"
	"github.com/golden0kamia/minager/panel/internal/pki"
	"github.com/golden0kamia/minager/panel/internal/store"
	"github.com/golden0kamia/minager/panel/internal/versions"
	"github.com/golden0kamia/minager/panel/internal/webui"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// version est remplacée au build (-ldflags "-X main.version=…").
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "reset-password":
			resetPassword(os.Args[2:])
			return
		case "version", "--version":
			fmt.Println("minager-panel", version)
			return
		}
	}
	host, _ := os.Hostname()
	var (
		dbURL       = flag.String("database-url", os.Getenv("MINAGER_DATABASE_URL"), "URL PostgreSQL (MINAGER_DATABASE_URL), requis")
		listen      = flag.String("listen", env("MINAGER_LISTEN", ":8080"), "adresse HTTP navigateur (MINAGER_LISTEN)")
		tlsCert     = flag.String("tls-cert", os.Getenv("MINAGER_TLS_CERT"), "certificat HTTPS navigateur (MINAGER_TLS_CERT), optionnel")
		tlsKey      = flag.String("tls-key", os.Getenv("MINAGER_TLS_KEY"), "clé HTTPS navigateur (MINAGER_TLS_KEY)")
		agentListen = flag.String("agent-listen", env("MINAGER_AGENT_LISTEN", ":8443"), "adresse mTLS agents (MINAGER_AGENT_LISTEN)")
		agentURL    = flag.String("agent-url", env("MINAGER_AGENT_URL", "https://"+host+":8443"), "URL du point d'entrée agents vue des agents (MINAGER_AGENT_URL)")
		agentSANs   = flag.String("agent-sans", os.Getenv("MINAGER_AGENT_SANS"), "noms/IP supplémentaires du certificat agents, séparés par des virgules (MINAGER_AGENT_SANS)")
		dataDir     = flag.String("data-dir", env("MINAGER_DATA_DIR", "./data"), "répertoire de la CA interne (MINAGER_DATA_DIR)")
		webDir      = flag.String("web-dir", os.Getenv("MINAGER_WEB_DIR"), "build du front à servir (MINAGER_WEB_DIR) ; vide = front intégré au binaire s'il existe, sinon API seule")
		secure      = flag.Bool("secure-cookies", os.Getenv("MINAGER_SECURE_COOKIES") == "true", "cookies Secure, à activer derrière HTTPS (MINAGER_SECURE_COOKIES=true)")
		origins     = flag.String("allowed-origins", os.Getenv("MINAGER_ALLOWED_ORIGINS"), "origines navigateur supplémentaires, ex. http://localhost:5173 (MINAGER_ALLOWED_ORIGINS)")
	)
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if *dbURL == "" {
		log.Error("MINAGER_DATABASE_URL (ou --database-url) requis")
		os.Exit(2)
	}
	if *tlsCert != "" {
		*secure = true
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, *dbURL)
	if err != nil {
		fatal(log, err)
	}
	defer st.Close()
	if err := bootstrapAdmin(ctx, st, log); err != nil {
		fatal(log, err)
	}

	ca, err := pki.LoadOrCreate(*dataDir)
	if err != nil {
		fatal(log, err)
	}
	u, err := url.Parse(*agentURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		fatal(log, errors.New("MINAGER_AGENT_URL doit être une URL https://hôte:port"))
	}
	sans := append([]string{u.Hostname(), "localhost", "127.0.0.1", "::1"}, splitList(*agentSANs)...)
	agentCert, err := ca.ServerCert(sans)
	if err != nil {
		fatal(log, err)
	}

	var webFS fs.FS
	webSrc := "aucun (API seule)"
	if *webDir != "" {
		webFS, webSrc = os.DirFS(*webDir), *webDir
	} else if embedded := webui.FS(); embedded != nil {
		webFS, webSrc = embedded, "intégré"
	}

	h := hub.New(st, log)
	if err := h.Load(ctx); err != nil {
		fatal(log, err)
	}
	a := &api.API{
		Store: st, Hub: h, CA: ca, Versions: versions.New(), Log: log,
		Cfg: api.Config{AgentURL: strings.TrimRight(*agentURL, "/"), SecureCookies: *secure, Web: webFS, AllowedOrigins: splitList(*origins)},
	}

	base := func(net.Listener) context.Context { return ctx }
	web := &http.Server{Addr: *listen, Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second, BaseContext: base}
	agents := &http.Server{Addr: *agentListen, Handler: a.AgentHandler(), TLSConfig: a.AgentTLSConfig(agentCert), ReadHeaderTimeout: 10 * time.Second, BaseContext: base}

	errc := make(chan error, 2)
	go func() {
		log.Info("écoute navigateur", "addr", *listen, "tls", *tlsCert != "", "front", webSrc, "version", version)
		if *tlsCert != "" {
			errc <- web.ListenAndServeTLS(*tlsCert, *tlsKey)
		} else {
			errc <- web.ListenAndServe()
		}
	}()
	go func() {
		log.Info("écoute agents (mTLS)", "addr", *agentListen, "url", *agentURL, "ca_fingerprint", ca.Fingerprint())
		errc <- agents.ListenAndServeTLS("", "")
	}()
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = st.PurgeSessions(ctx)
			}
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("serveur HTTP", "err", err)
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = web.Shutdown(shutdown)
	_ = agents.Shutdown(shutdown)
	log.Info("arrêt")
}

// bootstrapAdmin crée le compte « admin » si la base ne contient aucun utilisateur.
func bootstrapAdmin(ctx context.Context, st *store.Store, log *slog.Logger) error {
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	pw := os.Getenv("MINAGER_ADMIN_PASSWORD")
	generated := pw == ""
	if generated {
		pw = auth.RandomToken(12)
	} else if err := auth.ValidatePassword(pw); err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := st.CreateUser(ctx, "admin", hash, auth.RoleAdmin); err != nil {
		return err
	}
	if generated {
		log.Warn("compte administrateur créé — notez ce mot de passe, il ne sera plus affiché", "username", "admin", "password", pw)
	} else {
		log.Info("compte administrateur créé", "username", "admin")
	}
	return nil
}

// resetPassword : `minager-panel reset-password <utilisateur>` (accès perdu).
// Le mot de passe est lu dans MINAGER_NEW_PASSWORD, sinon généré et affiché.
// Ferme toutes les sessions de l'utilisateur.
func resetPassword(args []string) {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage : MINAGER_DATABASE_URL=… [MINAGER_NEW_PASSWORD=…] minager-panel reset-password <utilisateur>")
		os.Exit(2)
	}
	dbURL := os.Getenv("MINAGER_DATABASE_URL")
	if dbURL == "" {
		fatal(log, errors.New("MINAGER_DATABASE_URL requis"))
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		fatal(log, err)
	}
	defer st.Close()
	u, err := st.UserByName(ctx, args[0])
	if err != nil {
		fatal(log, fmt.Errorf("utilisateur %q: %w", args[0], err))
	}
	pw := os.Getenv("MINAGER_NEW_PASSWORD")
	generated := pw == ""
	if generated {
		pw = auth.RandomToken(12)
	} else if err := auth.ValidatePassword(pw); err != nil {
		fatal(log, err)
	}
	hash, err := auth.HashPassword(pw)
	if err == nil {
		err = st.UpdateUser(ctx, u.ID, "", hash)
	}
	if err != nil {
		fatal(log, err)
	}
	if generated {
		fmt.Printf("Nouveau mot de passe de %s : %s\n", u.Username, pw)
	} else {
		fmt.Printf("Mot de passe de %s modifié.\n", u.Username)
	}
}

func fatal(log *slog.Logger, err error) {
	log.Error(err.Error())
	os.Exit(1)
}
