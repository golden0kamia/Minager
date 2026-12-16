package velocitycfg

import (
	"strconv"
	"strings"
)

// Fichiers de forwarding des serveurs backend (relatifs au dossier du serveur).
const (
	PaperGlobalFile     = "config/paper-global.yml"
	FabricProxyLiteFile = "config/FabricProxy-Lite.toml"
)

func yamlQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

func blankOrComment(l string) bool {
	t := strings.TrimSpace(l)
	return t == "" || strings.HasPrefix(t, "#")
}

// blockEnd : fin du bloc YAML ouvert à la ligne start (première ligne
// significative d'indentation <= celle de start).
func blockEnd(lines []string, start int) int {
	ind := indentOf(lines[start])
	for i := start + 1; i < len(lines); i++ {
		if !blankOrComment(lines[i]) && indentOf(lines[i]) <= ind {
			return i
		}
	}
	return len(lines)
}

func findKey(lines []string, from, to, indent int, key string) int {
	for i := from; i < to; i++ {
		l := lines[i]
		if indentOf(l) == indent && strings.HasPrefix(l[indent:], key+":") {
			return i
		}
	}
	return -1
}

// PaperGlobal configure proxies.velocity dans config/paper-global.yml
// (Paper / Purpur 1.19+). Un fichier vide produit un fichier minimal que
// Paper complète au démarrage.
func PaperGlobal(b []byte, enabled, onlineMode bool, secret string) []byte {
	values := []KV{
		{"enabled", strconv.FormatBool(enabled)},
		{"online-mode", strconv.FormatBool(onlineMode)},
		{"secret", yamlQuote(secret)},
	}
	sub := func(ind string) []string {
		out := []string{ind + "velocity:"}
		for _, v := range values {
			out = append(out, ind+"  "+v.Key+": "+v.Value)
		}
		return out
	}
	lines := splitLines(b)
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	p := findKey(lines, 0, len(lines), 0, "proxies")
	if p < 0 {
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, "proxies:")
		lines = append(lines, sub("  ")...)
		return joinLines(append(lines, ""), b)
	}
	pEnd := blockEnd(lines, p)
	// indentation des enfants de proxies (2 chez Paper)
	ind := 2
	for i := p + 1; i < pEnd; i++ {
		if !blankOrComment(lines[i]) {
			ind = indentOf(lines[i])
			break
		}
	}
	v := findKey(lines, p+1, pEnd, ind, "velocity")
	if v < 0 {
		ins := sub(strings.Repeat(" ", ind))
		lines = append(lines[:p+1], append(ins, lines[p+1:]...)...)
		return joinLines(lines, b)
	}
	vEnd := blockEnd(lines, v)
	cind := ind + 2
	for i := v + 1; i < vEnd; i++ {
		if !blankOrComment(lines[i]) {
			cind = indentOf(lines[i])
			break
		}
	}
	pad := strings.Repeat(" ", cind)
	var missing []string
	for _, kv := range values {
		if i := findKey(lines, v+1, vEnd, cind, kv.Key); i >= 0 {
			lines[i] = pad + kv.Key + ": " + kv.Value
		} else {
			missing = append(missing, pad+kv.Key+": "+kv.Value)
		}
	}
	if len(missing) > 0 {
		lines = append(lines[:v+1], append(missing, lines[v+1:]...)...)
	}
	return joinLines(lines, b)
}

// FabricProxyLite écrit la configuration du mod FabricProxy-Lite (forwarding
// moderne pour Fabric ; le mod lui-même doit être installé dans mods/).
func FabricProxyLite(b []byte, onlineMode bool, secret string) []byte {
	if len(strings.TrimSpace(string(b))) == 0 {
		b = []byte("hackOnlineMode = true\nhackEarlySend = false\nhackMessageChain = true\n" +
			"disconnectMessage = \"This server requires you to connect with Velocity.\"\nsecret = \"\"\n")
	}
	return joinLines(SetTopKeys(splitLines(b), []KV{
		{"hackOnlineMode", strconv.FormatBool(onlineMode)},
		{"secret", Quote(secret)},
	}), b)
}
