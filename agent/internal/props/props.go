// Package props lit et modifie server.properties en conservant les
// commentaires, l'ordre des clés et les lignes inconnues.
package props

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

var reKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidKey indique si une clé est acceptable.
func ValidKey(k string) bool { return reKey.MatchString(k) }

// Parse renvoie les clés (ordre du fichier) et leurs valeurs.
func Parse(b []byte) ([]string, map[string]string) {
	var keys []string
	values := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := splitLine(line)
		if !ok {
			continue
		}
		if _, dup := values[k]; !dup {
			keys = append(keys, k)
		}
		values[k] = v
	}
	return keys, values
}

func splitLine(line string) (string, string, bool) {
	line = strings.TrimRight(line, "\r")
	t := strings.TrimLeft(line, " \t")
	if t == "" || t[0] == '#' || t[0] == '!' {
		return "", "", false
	}
	i := strings.IndexAny(t, "=:")
	if i < 0 {
		return unescape(strings.TrimSpace(t)), "", true
	}
	return unescape(strings.TrimSpace(t[:i])), unescape(strings.TrimLeft(t[i+1:], " \t")), true
}

// Update applique set au contenu : lignes existantes remplacées sur place,
// nouvelles clés ajoutées à la fin.
func Update(b []byte, set map[string]string) ([]byte, error) {
	for k, v := range set {
		if !ValidKey(k) {
			return nil, fmt.Errorf("clé invalide %q", k)
		}
		if len(v) > 4096 {
			return nil, fmt.Errorf("valeur trop longue pour %s", k)
		}
	}
	done := map[string]bool{}
	lines := strings.Split(string(b), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		k, _, ok := splitLine(line)
		if !ok {
			continue
		}
		if v, want := set[k]; want {
			lines[i] = k + "=" + escape(v)
			done[k] = true
		}
	}
	var extra []string
	for k := range set {
		if !done[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	for _, k := range extra {
		lines = append(lines, k+"="+escape(set[k]))
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

// escape suit java.util.Properties : non-ASCII en \uXXXX (lisible quel que
// soit l'encodage attendu par la version du serveur).
func escape(v string) string {
	var sb strings.Builder
	for i, r := range v {
		switch {
		case r == '\\':
			sb.WriteString(`\\`)
		case r == '\n':
			sb.WriteString(`\n`)
		case r == '\r':
			sb.WriteString(`\r`)
		case r == '\t':
			sb.WriteString(`\t`)
		case r == ' ' && i == 0:
			sb.WriteString(`\ `)
		case r < 0x20 || r > 0x7e:
			if r > 0xffff {
				r1, r2 := utf16Pair(r)
				fmt.Fprintf(&sb, `\u%04X\u%04X`, r1, r2)
			} else {
				fmt.Fprintf(&sb, `\u%04X`, r)
			}
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func utf16Pair(r rune) (rune, rune) {
	r -= 0x10000
	return 0xd800 + (r>>10)&0x3ff, 0xdc00 + r&0x3ff
}

func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var sb strings.Builder
	var hi rune
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			sb.WriteByte(c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			sb.WriteByte('\n')
		case 'r':
			sb.WriteByte('\r')
		case 't':
			sb.WriteByte('\t')
		case 'f':
			sb.WriteByte('\f')
		case 'u':
			if i+4 < len(s) {
				if n, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					r := rune(n)
					i += 4
					switch {
					case r >= 0xd800 && r < 0xdc00:
						hi = r
						continue
					case r >= 0xdc00 && r < 0xe000 && hi != 0:
						r = 0x10000 + (hi-0xd800)<<10 + (r - 0xdc00)
					}
					hi = 0
					if utf8.ValidRune(r) {
						sb.WriteRune(r)
					}
					continue
				}
			}
			sb.WriteByte('u')
		default:
			sb.WriteByte(s[i])
		}
	}
	return sb.String()
}
