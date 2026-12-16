// Package jars télécharge les jars serveur Paper / Purpur / Fabric et du proxy Velocity.
package jars

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

// UserAgent exigé par l'API PaperMC (fill).
const UserAgent = "minager/0.1 (https://github.com/golden0kamia/Minager)"

// Endpoints (modifiables pour les tests).
var (
	PaperAPI  = "https://fill.papermc.io/v3"
	PurpurAPI = "https://api.purpurmc.org/v2"
	FabricAPI = "https://meta.fabricmc.net/v2"
)

var client = &http.Client{Timeout: 10 * time.Minute}

func getJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Download télécharge le jar adapté dans dir/server.jar.
// log reçoit des messages de progression lisibles.
func Download(ctx context.Context, typ, version, dir string, log func(string)) error {
	var (
		url  string
		h    hash.Hash
		want string
	)
	switch typ {
	case protocol.ServerPaper, protocol.ServerVelocity:
		var b struct {
			ID        int `json:"id"`
			Downloads map[string]struct {
				Name      string `json:"name"`
				URL       string `json:"url"`
				Checksums struct {
					SHA256 string `json:"sha256"`
				} `json:"checksums"`
			} `json:"downloads"`
		}
		label := map[string]string{protocol.ServerPaper: "Paper", protocol.ServerVelocity: "Velocity"}[typ]
		if err := getJSON(ctx, PaperAPI+"/projects/"+typ+"/versions/"+version+"/builds/latest", &b); err != nil {
			return fmt.Errorf("version %s %s introuvable: %w", label, version, err)
		}
		d, ok := b.Downloads["server:default"]
		if !ok {
			return fmt.Errorf("aucun téléchargement %s server:default", label)
		}
		url, h, want = d.URL, sha256.New(), d.Checksums.SHA256
		log(fmt.Sprintf("%s %s build %d", label, version, b.ID))
	case protocol.ServerPurpur:
		var b struct {
			Build string `json:"build"`
			MD5   string `json:"md5"`
		}
		if err := getJSON(ctx, PurpurAPI+"/purpur/"+version+"/latest", &b); err != nil {
			return fmt.Errorf("version Purpur %s introuvable: %w", version, err)
		}
		url, h, want = PurpurAPI+"/purpur/"+version+"/"+b.Build+"/download", md5.New(), b.MD5
		log(fmt.Sprintf("Purpur %s build %s", version, b.Build))
	case protocol.ServerFabric:
		var loaders []struct {
			Loader struct {
				Version string `json:"version"`
				Stable  bool   `json:"stable"`
			} `json:"loader"`
		}
		if err := getJSON(ctx, FabricAPI+"/versions/loader/"+version, &loaders); err != nil || len(loaders) == 0 {
			return fmt.Errorf("version Fabric %s introuvable: %v", version, err)
		}
		loader := loaders[0].Loader.Version
		for _, l := range loaders {
			if l.Loader.Stable {
				loader = l.Loader.Version
				break
			}
		}
		var installers []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		if err := getJSON(ctx, FabricAPI+"/versions/installer", &installers); err != nil || len(installers) == 0 {
			return fmt.Errorf("installeur Fabric introuvable: %v", err)
		}
		installer := installers[0].Version
		for _, i := range installers {
			if i.Stable {
				installer = i.Version
				break
			}
		}
		url = FabricAPI + "/versions/loader/" + version + "/" + loader + "/" + installer + "/server/jar"
		log(fmt.Sprintf("Fabric %s loader %s installeur %s", version, loader, installer))
	default:
		return fmt.Errorf("type de serveur non supporté: %q", typ)
	}
	return fetch(ctx, url, filepath.Join(dir, "server.jar"), h, want, log)
}

func fetch(ctx context.Context, url, dest string, h hash.Hash, want string, log func(string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	var w io.Writer = f
	if h != nil {
		w = io.MultiWriter(f, h)
	}
	n, err := io.Copy(w, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if h != nil && want != "" {
		if got := hex.EncodeToString(h.Sum(nil)); got != want {
			os.Remove(tmp)
			return fmt.Errorf("somme de contrôle invalide (attendu %s, obtenu %s)", want, got)
		}
	}
	log(fmt.Sprintf("Téléchargé %.1f Mo", float64(n)/1e6))
	return os.Rename(tmp, dest)
}
