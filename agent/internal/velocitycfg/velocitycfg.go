// Package velocitycfg lit et modifie velocity.toml (proxy Velocity) et la
// configuration de forwarding des serveurs backend. Les fichiers sont édités
// ligne par ligne : commentaires et réglages non gérés sont conservés.
package velocitycfg

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/golden0kamia/minager/internal/protocol"
)

// defaultTOML : velocity.toml généré par Velocity 3.4 (config-version 2.7),
// point de départ des nouveaux proxys.
//
//go:embed default.toml
var defaultTOML []byte

var (
	reName   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	reHost   = regexp.MustCompile(`^[A-Za-z0-9*_][A-Za-z0-9.*_-]{0,252}$`)
	reAddr   = regexp.MustCompile(`^[A-Za-z0-9.:_\[\]-]{1,260}$`)
	reHeader = regexp.MustCompile(`^\s*\[([^\[\]]+)\]\s*(#.*)?$`)
)

var (
	forwardingModes = []string{protocol.ForwardingNone, protocol.ForwardingLegacy, protocol.ForwardingBungeeGuard, protocol.ForwardingModern}
	pingModes       = []string{"disabled", "mods", "description", "all"}
)

type file struct {
	Bind           string              `toml:"bind"`
	MOTD           string              `toml:"motd"`
	ShowMaxPlayers int                 `toml:"show-max-players"`
	OnlineMode     *bool               `toml:"online-mode"`
	Forwarding     string              `toml:"player-info-forwarding-mode"`
	Ping           string              `toml:"ping-passthrough"`
	Servers        map[string]any      `toml:"servers"`
	ForcedHosts    map[string][]string `toml:"forced-hosts"`
}

// Parse lit les réglages gérés de velocity.toml.
func Parse(b []byte) (protocol.VelocityConfig, error) {
	var f file
	if err := toml.Unmarshal(b, &f); err != nil {
		return protocol.VelocityConfig{}, fmt.Errorf("velocity.toml invalide : %w", err)
	}
	c := protocol.VelocityConfig{
		Bind:            f.Bind,
		MOTD:            f.MOTD,
		ShowMaxPlayers:  f.ShowMaxPlayers,
		OnlineMode:      f.OnlineMode == nil || *f.OnlineMode,
		ForwardingMode:  strings.ToLower(f.Forwarding),
		PingPassthrough: strings.ToLower(f.Ping),
		Servers:         []protocol.VelocityServer{},
		Try:             []string{},
		ForcedHosts:     []protocol.ForcedHost{},
	}
	if c.ForwardingMode == "" {
		c.ForwardingMode = protocol.ForwardingNone
	}
	if c.PingPassthrough == "" {
		c.PingPassthrough = "disabled"
	}
	lines := splitLines(b)
	for _, k := range keyOrder(lines, "servers") {
		v, ok := f.Servers[k]
		if !ok {
			continue
		}
		if k == "try" {
			if arr, ok := v.([]any); ok {
				for _, x := range arr {
					if s, ok := x.(string); ok {
						c.Try = append(c.Try, s)
					}
				}
			}
			continue
		}
		if addr, ok := v.(string); ok {
			c.Servers = append(c.Servers, protocol.VelocityServer{Name: k, Address: addr})
		}
	}
	for _, h := range keyOrder(lines, "forced-hosts") {
		if s, ok := f.ForcedHosts[h]; ok {
			c.ForcedHosts = append(c.ForcedHosts, protocol.ForcedHost{Host: h, Servers: append([]string{}, s...)})
		}
	}
	return c, nil
}

// Validate vérifie et normalise une configuration avant écriture.
func Validate(c *protocol.VelocityConfig) error {
	c.ForwardingMode = strings.ToLower(strings.TrimSpace(c.ForwardingMode))
	c.PingPassthrough = strings.ToLower(strings.TrimSpace(c.PingPassthrough))
	switch {
	case strings.ContainsAny(c.MOTD, "\r\n") || len(c.MOTD) > 1024:
		return errors.New("MOTD : une seule ligne, 1024 caractères max")
	case c.ShowMaxPlayers < 0 || c.ShowMaxPlayers > 1_000_000:
		return errors.New("nombre de joueurs affiché entre 0 et 1 000 000")
	case !slices.Contains(forwardingModes, c.ForwardingMode):
		return fmt.Errorf("mode de forwarding invalide %q", c.ForwardingMode)
	case !slices.Contains(pingModes, c.PingPassthrough):
		return fmt.Errorf("ping-passthrough invalide %q", c.PingPassthrough)
	case len(c.Servers) > 200 || len(c.ForcedHosts) > 200:
		return errors.New("200 serveurs / hôtes forcés max")
	}
	if c.Bind != "" {
		if err := checkAddr(c.Bind); err != nil {
			return fmt.Errorf("bind : %w", err)
		}
	}
	names := map[string]bool{}
	for i := range c.Servers {
		sv := &c.Servers[i]
		sv.Name, sv.Address = strings.TrimSpace(sv.Name), strings.TrimSpace(sv.Address)
		if !reName.MatchString(sv.Name) || sv.Name == "try" {
			return fmt.Errorf("nom de serveur invalide %q (lettres, chiffres, _ et -, 32 max)", sv.Name)
		}
		if names[strings.ToLower(sv.Name)] {
			return fmt.Errorf("serveur %q déclaré deux fois", sv.Name)
		}
		names[strings.ToLower(sv.Name)] = true
		if err := checkAddr(sv.Address); err != nil {
			return fmt.Errorf("serveur %s : %w", sv.Name, err)
		}
	}
	known := func(n string) bool { return names[strings.ToLower(n)] }
	var try []string
	for _, t := range c.Try {
		t = strings.TrimSpace(t)
		if !known(t) {
			return fmt.Errorf("try : serveur %q non déclaré", t)
		}
		if !slices.Contains(try, t) {
			try = append(try, t)
		}
	}
	c.Try = try
	if c.Try == nil {
		c.Try = []string{}
	}
	hosts := map[string]bool{}
	for i := range c.ForcedHosts {
		fh := &c.ForcedHosts[i]
		fh.Host = strings.ToLower(strings.TrimSpace(fh.Host))
		if !reHost.MatchString(fh.Host) {
			return fmt.Errorf("hôte forcé invalide %q", fh.Host)
		}
		if hosts[fh.Host] {
			return fmt.Errorf("hôte forcé %q déclaré deux fois", fh.Host)
		}
		hosts[fh.Host] = true
		if len(fh.Servers) == 0 {
			return fmt.Errorf("hôte forcé %s : au moins un serveur", fh.Host)
		}
		for _, s := range fh.Servers {
			if !known(s) {
				return fmt.Errorf("hôte forcé %s : serveur %q non déclaré", fh.Host, s)
			}
		}
	}
	return nil
}

func checkAddr(a string) error {
	host, port, err := net.SplitHostPort(a)
	if err != nil || host == "" || !reAddr.MatchString(a) {
		return fmt.Errorf("adresse invalide %q (attendu hôte:port)", a)
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("port invalide dans %q", a)
	}
	return nil
}

// Update écrit la configuration c dans le contenu b de velocity.toml.
// Un Bind vide laisse bind inchangé.
func Update(b []byte, c protocol.VelocityConfig) ([]byte, error) {
	if err := Validate(&c); err != nil {
		return nil, err
	}
	lines := splitLines(b)
	top := []KV{
		{"motd", Quote(c.MOTD)},
		{"show-max-players", strconv.Itoa(c.ShowMaxPlayers)},
		{"online-mode", strconv.FormatBool(c.OnlineMode)},
		{"player-info-forwarding-mode", Quote(strings.ToUpper(c.ForwardingMode))},
		{"ping-passthrough", Quote(strings.ToUpper(c.PingPassthrough))},
	}
	if c.Bind != "" {
		top = append([]KV{{"bind", Quote(c.Bind)}}, top...)
	}
	lines = SetTopKeys(lines, top)

	var servers []string
	for _, s := range c.Servers {
		servers = append(servers, s.Name+" = "+Quote(s.Address))
	}
	servers = append(servers, "try = "+quoteList(c.Try))
	lines = replaceSection(lines, "servers", servers)

	var forced []string
	for _, fh := range c.ForcedHosts {
		forced = append(forced, Quote(fh.Host)+" = "+quoteList(fh.Servers))
	}
	lines = replaceSection(lines, "forced-hosts", forced)

	out := joinLines(lines, b)
	if _, err := Parse(out); err != nil {
		return nil, fmt.Errorf("résultat invalide : %w", err)
	}
	return out, nil
}

// SetBind ne modifie que l'adresse d'écoute.
func SetBind(b []byte, bind string) ([]byte, error) {
	if err := checkAddr(bind); err != nil {
		return nil, err
	}
	out := joinLines(SetTopKeys(splitLines(b), []KV{{"bind", Quote(bind)}}), b)
	if _, err := Parse(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Default renvoie le velocity.toml d'un nouveau proxy : forwarding moderne,
// aucun serveur déclaré.
func Default(bind, motd string) []byte {
	out, err := Update(defaultTOML, protocol.VelocityConfig{
		Bind: bind, MOTD: motd, ShowMaxPlayers: 100, OnlineMode: true,
		ForwardingMode: protocol.ForwardingModern, PingPassthrough: "disabled",
	})
	if err != nil {
		panic("velocitycfg: modèle invalide : " + err.Error())
	}
	return out
}

// NewSecret génère un secret de forwarding (24 caractères alphanumériques).
func NewSecret() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// Quote encode une chaîne TOML (basic string).
func Quote(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			sb.WriteString(`\"`)
		case r == '\\':
			sb.WriteString(`\\`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&sb, `\u%04X`, r)
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

func quoteList(l []string) string {
	q := make([]string, len(l))
	for i, s := range l {
		q[i] = Quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// ---------- Édition ligne par ligne ----------

// KV : clé TOML et valeur déjà encodée.
type KV struct{ Key, Value string }

func splitLines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}

// joinLines conserve les fins de ligne du fichier d'origine.
func joinLines(lines []string, orig []byte) []byte {
	nl := "\n"
	if strings.Contains(string(orig), "\r\n") {
		nl = "\r\n"
	}
	return []byte(strings.Join(lines, nl))
}

func firstHeader(lines []string) int {
	for i, l := range lines {
		if reHeader.MatchString(l) {
			return i
		}
	}
	return len(lines)
}

func keyRe(key string) *regexp.Regexp {
	return regexp.MustCompile(`^\s*(` + regexp.QuoteMeta(key) + `|"` + regexp.QuoteMeta(key) + `")\s*=`)
}

// SetTopKeys remplace (ou ajoute avant la première table) des clés de
// premier niveau d'un fichier TOML.
func SetTopKeys(lines []string, kvs []KV) []string {
	end := firstHeader(lines)
	var missing []string
	for _, p := range kvs {
		re, found := keyRe(p.Key), false
		for i := 0; i < end; i++ {
			if re.MatchString(lines[i]) {
				lines[i] = p.Key + " = " + p.Value
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, p.Key+" = "+p.Value)
		}
	}
	if len(missing) == 0 {
		return lines
	}
	if end < len(lines) {
		missing = append(missing, "")
	}
	return slices.Insert(lines, end, missing...)
}

// SetTopKey modifie une clé de premier niveau (valeur déjà encodée).
func SetTopKey(b []byte, key, value string) []byte {
	return joinLines(SetTopKeys(splitLines(b), []KV{{key, value}}), b)
}

func sectionBounds(lines []string, name string) (start, end int) {
	start = -1
	for i, l := range lines {
		m := reHeader.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if start >= 0 {
			return start, i
		}
		if strings.Trim(strings.TrimSpace(m[1]), `"`) == name {
			start = i
		}
	}
	return start, len(lines)
}

// replaceSection remplace le contenu d'une table (les commentaires en tête
// de table sont conservés) ; la table est ajoutée à la fin si absente.
func replaceSection(lines []string, name string, body []string) []string {
	start, end := sectionBounds(lines, name)
	if start < 0 {
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		out := append(lines, "", "["+name+"]")
		return append(append(out, body...), "")
	}
	keep := start + 1
	for keep < end && strings.HasPrefix(strings.TrimSpace(lines[keep]), "#") {
		keep++
	}
	out := append([]string{}, lines[:keep]...)
	out = append(out, body...)
	if end < len(lines) {
		out = append(out, "")
	}
	return append(out, lines[end:]...)
}

// keyOrder renvoie les clés d'une table dans l'ordre du fichier.
func keyOrder(lines []string, name string) []string {
	start, end := sectionBounds(lines, name)
	if start < 0 {
		return nil
	}
	reKey := regexp.MustCompile(`^\s*("(?:[^"\\]|\\.)*"|[A-Za-z0-9_-]+)\s*=`)
	var keys []string
	for _, l := range lines[start+1 : end] {
		m := reKey.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		k := m[1]
		if strings.HasPrefix(k, `"`) {
			if u, err := strconv.Unquote(k); err == nil {
				k = u
			}
		}
		keys = append(keys, k)
	}
	return keys
}
