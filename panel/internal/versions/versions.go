// Package versions liste les versions Minecraft (ou de Velocity) disponibles
// par type de serveur.
package versions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

const userAgent = "minager/0.1 (https://github.com/golden0kamia/Minager)"

// Lister interroge les API amont avec un cache d'une heure.
type Lister struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]entry
}

type entry struct {
	at   time.Time
	list []string
}

// New crée un lister.
func New() *Lister {
	return &Lister{client: &http.Client{Timeout: 15 * time.Second}, cache: map[string]entry{}}
}

// List renvoie les versions stables, la plus récente en premier.
func (l *Lister) List(ctx context.Context, typ string) ([]string, error) {
	l.mu.Lock()
	if e, ok := l.cache[typ]; ok && time.Since(e.at) < time.Hour {
		l.mu.Unlock()
		return e.list, nil
	}
	l.mu.Unlock()

	var list []string
	var err error
	switch typ {
	case protocol.ServerPaper:
		var r struct {
			Versions map[string][]string `json:"versions"`
		}
		err = l.get(ctx, "https://fill.papermc.io/v3/projects/paper", &r)
		for _, vs := range r.Versions {
			list = append(list, vs...)
		}
	case protocol.ServerVelocity:
		var r struct {
			Versions map[string][]string `json:"versions"`
		}
		err = l.get(ctx, "https://fill.papermc.io/v3/projects/velocity", &r)
		for _, vs := range r.Versions {
			for _, v := range vs {
				if Compare(v, "3") >= 0 { // 1.x : obsolète
					list = append(list, v)
				}
			}
		}
	case protocol.ServerPurpur:
		var r struct {
			Versions []string `json:"versions"`
		}
		err = l.get(ctx, "https://api.purpurmc.org/v2/purpur", &r)
		list = r.Versions
	case protocol.ServerFabric:
		var r []struct {
			Version string `json:"version"`
			Stable  bool   `json:"stable"`
		}
		err = l.get(ctx, "https://meta.fabricmc.net/v2/versions/game", &r)
		for _, v := range r {
			if v.Stable {
				list = append(list, v.Version)
			}
		}
	default:
		return nil, fmt.Errorf("type inconnu %q", typ)
	}
	if err != nil {
		return nil, err
	}
	stable := list[:0]
	for _, v := range list {
		if !strings.ContainsAny(v, "-w ") { // exclut snapshots, pre, rc
			stable = append(stable, v)
		}
	}
	sort.Slice(stable, func(i, j int) bool { return Compare(stable[i], stable[j]) > 0 })
	l.mu.Lock()
	l.cache[typ] = entry{at: time.Now(), list: stable}
	l.mu.Unlock()
	return stable, nil
}

func (l *Lister) get(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := l.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Compare compare deux versions numériques (1.21.4, 26.1.2).
func Compare(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
